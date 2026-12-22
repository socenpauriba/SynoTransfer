package main

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/cases"
	"golang.org/x/text/unicode/norm"
)

// The host exports metadata, never a password or a DSM session. A matching
// record only lets an account attempt normal File Station login and MFA.
type DirectoryConfig struct {
	File          string   `json:"file"`
	ExcludeUsers  []string `json:"excludeUsers,omitempty"`
	ExcludeGroups []string `json:"excludeGroups,omitempty"`
	PublishGroups []string `json:"publishGroups,omitempty"`
}

const directoryLifetime = 45 * time.Minute
const directoryLimit = 8 << 20

var errDirectory = errors.New("directory_unavailable")

func directoryName(s string) bool {
	return s != "" && s != "." && s != ".." && !strings.HasPrefix(s, "-") && len(s) <= 256 && single(s, 128) &&
		!strings.ContainsAny(s, "/\\:[]") && strings.IndexFunc(s, func(r rune) bool { return unicode.Is(unicode.Cf, r) || r == utf8.RuneError }) < 0
}

func (d DirectoryConfig) valid(passwordFile string) bool {
	if !filepath.IsAbs(d.File) || d.File != filepath.Join(filepath.Dir(passwordFile), "dsm-users.json") || d.File == passwordFile {
		return false
	}
	for _, list := range [][]string{d.ExcludeUsers, d.ExcludeGroups, d.PublishGroups} {
		for _, s := range list {
			if !directoryName(s) {
				return false
			}
		}
	}
	return true
}

func directoryKey(name string) string { return cases.Fold().String(norm.NFC.String(name)) }

func directoryMatch(names []string, name string) bool {
	key := directoryKey(name)
	for _, s := range names {
		if directoryKey(s) == key {
			return true
		}
	}
	return false
}

func (c Config) excludedName(name string) bool {
	return directoryMatch([]string{"admin", "guest", c.NAS.Service}, name) || directoryMatch(c.NAS.Directory.ExcludeUsers, name)
}

type directoryUser struct {
	Name   string   `json:"name"`
	UID    int      `json:"uid"`
	Email  string   `json:"email"`
	Groups []string `json:"groups"`
}

type directoryFile struct {
	Version   int             `json:"version"`
	Generated time.Time       `json:"generatedAt"`
	Users     []directoryUser `json:"users"`
}

type directorySnapshot struct {
	members          map[string]TeamMember
	generated, until time.Time
	stamp            string
	conflicts        int
}

func (a *app) directoryInfo() any {
	if a.cfg.NAS.Directory == nil {
		return nil
	}
	d := a.directory.Load()
	if d == nil || !now().Before(d.until) {
		return obj{"available": false}
	}
	return obj{"available": true, "updated": d.generated, "accounts": len(d.members), "conflicts": d.conflicts}
}

func readDirectory(path string) ([]byte, error) {
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 || info.Size() > directoryLimit {
		return nil, errDirectory
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, errDirectory
	}
	defer f.Close()
	if fi, e := f.Stat(); e != nil || !os.SameFile(info, fi) || fi.Mode().Perm()&0077 != 0 {
		return nil, errDirectory
	}
	data, err := io.ReadAll(io.LimitReader(f, directoryLimit+1))
	if err != nil || len(data) > directoryLimit || !utf8.Valid(data) {
		return nil, errDirectory
	}
	return data, nil
}

type directoryID struct {
	Name   string `json:"name"`
	UID    int    `json:"uid"`
	Manual bool   `json:"manual"`
}

func (c Config) parseDirectory(data []byte) (*directorySnapshot, []directoryID, error) {
	var file directoryFile
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&file) != nil || decoder.Decode(new(any)) != io.EOF || file.Version != 1 || file.Users == nil ||
		file.Generated.After(now().Add(2*time.Minute)) || !now().Before(file.Generated.Add(directoryLifetime)) {
		return nil, nil, errDirectory
	}
	d := c.NAS.Directory
	snapshot := &directorySnapshot{members: make(map[string]TeamMember), generated: file.Generated, until: file.Generated.Add(directoryLifetime), stamp: sha(string(data))}
	names := map[string]bool{}
	uids := map[int]bool{}
	manualNames := map[string]string{}
	for name := range c.Team {
		manualNames[directoryKey(name)] = name
	}
	ids := make([]directoryID, 0, len(file.Users))
	for _, u := range file.Users {
		key := directoryKey(u.Name)
		if !directoryName(u.Name) || names[key] || uids[u.UID] || u.Groups == nil || len(u.Groups) == 0 {
			return nil, nil, errDirectory
		}
		names[key], uids[u.UID] = true, true
		if u.UID < 1026 || u.UID > 20000 || c.excludedName(u.Name) {
			continue
		}
		m, manual := c.Team[u.Name]
		if m.Disabled || !manual && manualNames[key] != "" {
			continue
		}
		publish := len(d.PublishGroups) == 0
		blocked := false
		for _, group := range u.Groups {
			if !directoryName(group) {
				return nil, nil, errDirectory
			}
			if strings.EqualFold(group, "administrators") || directoryMatch(d.ExcludeGroups, group) {
				blocked = true
			}
			if directoryMatch(d.PublishGroups, group) {
				publish = true
			}
		}
		if blocked {
			continue
		}
		if !manual {
			m.Publish = publish
		}
		if m.Email == "" && validEmail(u.Email) {
			m.Email = u.Email
		}
		snapshot.members[u.Name] = m
		ids = append(ids, directoryID{u.Name, u.UID, manual})
	}
	return snapshot, ids, nil
}

// Bind an existing manual entry only on explicit opt-in via team. A rename,
// changed UID or unclaimed historical account must not inherit MFA or links.
func bindDirectory(ctx context.Context, tx *sql.Tx, s *directorySnapshot, ids []directoryID) error {
	data := toJSON(ids)
	const incoming = `jsonb_to_recordset($1::jsonb) d(name text,uid integer,manual boolean)`
	if _, e := tx.ExecContext(ctx, `UPDATE members m SET directory_uid=d.uid FROM `+incoming+`
  WHERE d.manual AND m.name=d.name AND m.directory_uid IS NULL
  AND NOT EXISTS (SELECT 1 FROM members p WHERE p.directory_uid=d.uid)`, data); e != nil {
		return e
	}
	if _, e := tx.ExecContext(ctx, `INSERT INTO members(name,directory_uid,language)
  SELECT d.name,d.uid,COALESCE(s.config->>'language','ca') FROM `+incoming+` CROSS JOIN settings s
  WHERE s.singleton ON CONFLICT DO NOTHING`, data); e != nil {
		return e
	}
	rows, err := tx.QueryContext(ctx, `SELECT d.name FROM `+incoming+`
  WHERE NOT EXISTS (SELECT 1 FROM members m WHERE m.name=d.name AND m.directory_uid=d.uid)`, data)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return err
		}
		delete(s.members, name)
		s.conflicts++
	}
	return rows.Err()
}

// Use the same identity checks as a real import. Neither the trial bindings
// nor any changes to sessions are retained. The result contains no user data.
func (c Config) checkDirectory(ctx context.Context, db *sql.DB) (obj, error) {
	if c.NAS.Directory == nil {
		return nil, errors.New("directory_not_configured")
	}
	data, err := readDirectory(c.NAS.Directory.File)
	if err != nil {
		return nil, err
	}
	s, ids, err := c.parseDirectory(data)
	if err != nil {
		return nil, err
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if err = bindDirectory(ctx, tx, s, ids); err != nil {
		return nil, err
	}
	if s.conflicts != 0 {
		return nil, errors.New("directory_identity_conflict")
	}
	admins, addresses := 0, 0
	for _, m := range s.members {
		if m.Admin {
			admins++
		}
		if m.Email != "" {
			addresses++
		}
	}
	if admins == 0 {
		return nil, errors.New("directory_no_admin")
	}
	return obj{"accounts": len(s.members), "admins": admins, "addresses": addresses}, nil
}

func expireExcluded(ctx context.Context, tx *sql.Tx, active map[string]TeamMember) error {
	names := make([]string, 0, len(active))
	for name := range active {
		names = append(names, name)
	}
	data := toJSON(names)
	// Lock in the same order as factor(). Expired enrollments and grant boxes
	// are then logged out of DSM by the regular maintenance loop.
	for _, q := range []string{`UPDATE enrollment SET expires=now() WHERE expires>now() AND`,
		`UPDATE members SET valid_until=now(),enroll_code='',enroll_until=NULL WHERE (valid_until>now() OR enroll_code<>'') AND`,
		`DELETE FROM sessions WHERE`} {
		if _, e := tx.ExecContext(ctx, q+` name NOT IN (SELECT jsonb_array_elements_text($1::jsonb))`, data); e != nil {
			return e
		}
	}
	return nil
}

// Called before serving requests and then by the single maintenance loop.
// A failed import must never restore access to a previously excluded account.
func (a *app) syncDirectory(ctx context.Context) {
	d := a.cfg.NAS.Directory
	if d == nil {
		return
	}
	previous := a.directory.Load()
	data, err := readDirectory(d.File)
	if err == nil && previous != nil && now().Before(previous.until) && previous.stamp == sha(string(data)) {
		return
	}
	var s *directorySnapshot
	var ids []directoryID
	if err == nil {
		s, ids, err = a.cfg.parseDirectory(data)
	}
	if err != nil {
		if previous != nil && previous.stamp == "" {
			return
		}
		log.Print("directory_unavailable")
		s = &directorySnapshot{}
	}
	if err := transact(ctx, a.db, func(tx *sql.Tx) error {
		if s.stamp != "" {
			if e := bindDirectory(ctx, tx, s, ids); e != nil {
				return e
			}
		}
		return expireExcluded(ctx, tx, s.members)
	}); err != nil {
		a.directory.Store(nil)
		log.Print("directory_sync_failed")
		return
	}
	a.directory.Store(s)
	if s.conflicts > 0 {
		log.Printf("directory_identity_conflicts count=%d", s.conflicts)
	}
}
