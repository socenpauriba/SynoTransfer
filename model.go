package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"regexp"
	"slices"
	"strings"
	"synotransfer/internal/nas"
	"time"
	"unicode"
	"unicode/utf8"
)

type Brand struct {
	Name       string `json:"name"`
	Accent     string `json:"accent"`
	Background string `json:"background"`
	Logo       string `json:"logo"`
	Art        string `json:"art"`
	Font       string `json:"font"`
	Layout     string `json:"layout"`
	Welcome    string `json:"welcome"`
	Footer     string `json:"footer"`
	Button     string `json:"button"`
	Subject    string `json:"subject"`
	Body       string `json:"body"`
}

// Gate branding is visible before a password or email check. Keep private
// request text and email templates out of the unauthenticated response.
func (b Brand) presentation() Brand {
	b.Welcome = ""
	b.Footer = ""
	b.Button = ""
	b.Subject = ""
	b.Body = ""
	return b
}

type Policy struct {
	Default   string   `json:"default"`
	Allowed   []string `json:"allowed"`
	Days      int      `json:"days"`
	MaxDays   int      `json:"maxDays"`
	Permanent bool     `json:"permanent"`
}
type Settings struct {
	Brand           Brand             `json:"brand"`
	Policies        map[string]Policy `json:"policies"`
	Roots           []string          `json:"roots"`
	Receive         []string          `json:"receive"`
	Inbox           string            `json:"inbox"`
	AutoShares      bool              `json:"autoShares,omitempty"`
	AutoSources     bool              `json:"autoSources,omitempty"`
	ExcludedSources []string          `json:"excludedSources,omitempty"`
	// Incoming files are checked unless an administrator opts out.
	SkipIncomingScan bool   `json:"skipIncomingScan,omitempty"`
	ScanOutgoing     bool   `json:"scanOutgoing,omitempty"`
	KeepDays         int    `json:"keepDays"`
	AutoDelete       bool   `json:"autoDelete"`
	Provider         string `json:"provider"`
	MaxFile          int64  `json:"maxFile"`
	MaxBatch         int64  `json:"maxBatch"`
	MaxFiles         int    `json:"maxFiles"`
	Language         string `json:"language"`
}

func defaults(c Config) Settings {
	base := Policy{"open", []string{"open", "password", "email"}, 7, 30, false}
	request := base
	request.Permanent = true
	return Settings{Brand: Brand{Name: "SynoTransfer", Accent: "#164f42", Background: "#edf2ed", Font: "sans", Layout: "split"},
		Policies: map[string]Policy{"send": base, "request": request, "share": base},
		Roots:    c.NAS.Roots, Receive: c.NAS.Roots, Inbox: c.NAS.Inbox, AutoShares: c.NAS.DiscoverShares, KeepDays: 14, Provider: "capture",
		MaxFile: min(c.Capacity, 500_000_000_000), MaxBatch: min(c.Capacity, 1_000_000_000_000), MaxFiles: 10000, Language: "ca"}
}
func clean(s string, n int) bool {
	return utf8.ValidString(s) && utf8.RuneCountInString(s) <= n && strings.TrimSpace(s) == s && strings.IndexFunc(s, func(r rune) bool { return r != '\n' && unicode.IsControl(r) }) == -1
}
func single(s string, n int) bool { return !strings.Contains(s, "\n") && clean(s, n) }

var colorPattern = regexp.MustCompile(`^#[A-Fa-f0-9]{6}$`)

func (b Brand) valid() bool {
	return single(b.Name, 80) && b.Name != "" && colorPattern.MatchString(b.Accent) && colorPattern.MatchString(b.Background) &&
		(b.Logo == "" || idPattern.MatchString(b.Logo)) && (b.Art == "" || idPattern.MatchString(b.Art)) &&
		slices.Contains([]string{"sans", "serif", "mono"}, b.Font) && slices.Contains([]string{"split", "compact"}, b.Layout) &&
		clean(b.Welcome, 600) && clean(b.Footer, 500) && single(b.Button, 56) && single(b.Subject, 120) && clean(b.Body, 1800)
}
func (p Policy) allowsDays(days int) bool {
	return days == 0 && p.Permanent || days > 0 && days <= p.MaxDays
}

func (p Policy) valid() bool {
	if len(p.Allowed) == 0 || len(p.Allowed) > 3 || !slices.Contains(p.Allowed, p.Default) || p.Days < 1 || p.Days > p.MaxDays || p.MaxDays > 3650 {
		return false
	}
	for _, v := range p.Allowed {
		if !slices.Contains([]string{"open", "password", "email"}, v) {
			return false
		}
	}
	return true
}
func (a *app) validSettings(s Settings) bool {
	if ((s.AutoShares || s.AutoSources) && !a.cfg.NAS.DiscoverShares) || !s.Brand.valid() || len(s.Policies) != 3 || s.KeepDays < 1 || s.KeepDays > 3650 || s.MaxFile < 1 || s.MaxFile > maxSize || s.MaxFile > s.MaxBatch ||
		s.MaxFile > a.cfg.Capacity || s.MaxBatch > 1<<52 || s.MaxFiles < 1 || s.MaxFiles > 50000 || len(s.Roots) > 100 || len(s.Receive) > 100 ||
		!slices.Contains(a.providers(), s.Provider) || !nas.Allowed(s.Inbox, s.Receive) || !a.hasLang(s.Language) {
		return false
	}
	for _, k := range []string{"send", "request", "share"} {
		if !s.Policies[k].valid() {
			return false
		}
	}
	if len(s.ExcludedSources) > 100 {
		return false
	}
	for _, p := range s.ExcludedSources {
		if !nas.Valid(p) {
			return false
		}
	}
	for _, r := range s.Roots {
		if !nas.Allowed(r, a.cfg.NAS.Roots) {
			return false
		}
	}
	for _, r := range s.Receive {
		if !nas.Allowed(r, s.Roots) {
			return false
		}
	}
	return true
}

type Field struct {
	Label    string `json:"label"`
	Required bool   `json:"required"`
}
type Options struct {
	Title         string   `json:"title"`
	Message       string   `json:"message"`
	Language      string   `json:"language"`
	Protection    string   `json:"protection"`
	Emails        []string `json:"emails"`
	Days          int      `json:"days"`
	MaxUses       int64    `json:"maxUses"`
	Brand         Brand    `json:"brand"`
	Notify        bool     `json:"notify"`
	Destination   string   `json:"destination"`
	DestinationID string   `json:"destinationId"`
	Sources       []string `json:"sources"`
	Automatic     bool     `json:"automatic"`
	IncludeNew    bool     `json:"includeNew"`
	MaxFiles      int      `json:"maxFiles"`
	MaxFile       int64    `json:"maxFile"`
	MaxBatch      int64    `json:"maxBatch"`
	Extensions    []string `json:"extensions"`
	Fields        []Field  `json:"fields"`
	Receipt       bool     `json:"receipt"`
	Expected      int      `json:"expected"`
}

var extensionPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,15}$`)

func (a *app) optionsValid(kind string, o *Options, st Settings) bool {
	p, ok := st.Policies[kind]
	if !ok || !slices.Contains(p.Allowed, o.Protection) || !p.allowsDays(o.Days) || o.MaxUses < 0 || o.MaxUses > 1000000 ||
		!a.hasLang(o.Language) || !single(o.Title, 140) || o.Title == "" || !clean(o.Message, 2400) || !o.Brand.valid() ||
		o.Receipt && o.Protection != "email" || len(o.Emails) > 100 || o.Protection == "email" && len(o.Emails) == 0 || len(o.Fields) > 10 || len(o.Extensions) > 100 {
		return false
	}
	seen := map[string]bool{}
	for i, x := range o.Emails {
		v := strings.ToLower(strings.TrimSpace(x))
		if !validEmail(v) || seen[v] {
			return false
		}
		o.Emails[i] = v
		seen[v] = true
	}
	if o.MaxFile == 0 {
		o.MaxFile = st.MaxFile
	}
	if o.MaxBatch == 0 {
		o.MaxBatch = st.MaxBatch
	}
	if o.MaxFiles == 0 {
		o.MaxFiles = st.MaxFiles
	}
	if o.MaxFile < 1 || o.MaxFile > st.MaxFile || o.MaxBatch < 1 || o.MaxBatch > st.MaxBatch || o.MaxFiles < 1 || o.MaxFiles > st.MaxFiles {
		return false
	}
	for _, x := range o.Extensions {
		if !extensionPattern.MatchString(x) {
			return false
		}
	}
	for _, f := range o.Fields {
		if f.Label == "" || !single(f.Label, 100) {
			return false
		}
	}
	if kind == "send" && (o.Expected < 1 || o.Expected > o.MaxFiles) {
		return false
	}
	if kind == "share" && (len(o.Sources) == 0 || len(o.Sources) > 500) {
		return false
	}
	if kind != "share" {
		o.Sources = nil
	}
	if kind != "request" {
		o.Fields = nil
		o.Destination = ""
		o.Receipt = false
	}
	return true
}

type Link struct {
	ID          string     `json:"id"`
	Owner       string     `json:"owner"`
	Kind        string     `json:"kind"`
	State       string     `json:"state"`
	Opt         Options    `json:"options"`
	Password    string     `json:"-"`
	Created     time.Time  `json:"created"`
	Expires     *time.Time `json:"expires"`
	Uses        int64      `json:"uses"`
	Visits      int64      `json:"visits"`
	Bytes       int64      `json:"bytes"`
	Complete    int64      `json:"complete"`
	Partial     int64      `json:"partial"`
	Revision    int64      `json:"-"`
	EditVersion int64      `json:"revision"`
	URL         string     `json:"url,omitempty"`
}

func (l Link) live() bool {
	return l.State == "active" && (l.Expires == nil || now().Before(*l.Expires))
}

type scanner interface{ Scan(...any) error }

const linkColumns = `id,owner,kind,state,options,password,created,expires,uses,visits,bytes,complete,partial,revision,edit_version`

func scanLink(r scanner) (l Link, err error) {
	var opts []byte
	err = r.Scan(&l.ID, &l.Owner, &l.Kind, &l.State, &opts, &l.Password, &l.Created, &l.Expires, &l.Uses, &l.Visits, &l.Bytes, &l.Complete, &l.Partial, &l.Revision, &l.EditVersion)
	if err == nil {
		err = json.Unmarshal(opts, &l.Opt)
	}
	if l.State == "active" && l.Expires != nil && !now().Before(*l.Expires) {
		l.State = "expired"
	}
	return
}

type dbOps interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
	ExecContext(context.Context, string, ...any) (sql.Result, error)
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

func getLink(ctx context.Context, q dbOps, key string, lock bool) (Link, error) {
	if !idPattern.MatchString(key) {
		return Link{}, sql.ErrNoRows
	}
	query := "SELECT " + linkColumns + " FROM links WHERE id=$1"
	if lock {
		query += " FOR UPDATE"
	}
	return scanLink(q.QueryRowContext(ctx, query, key))
}
func (a *app) settings(ctx context.Context) (Settings, int, error) {
	var s Settings
	var data []byte
	var ver int
	err := a.db.QueryRowContext(ctx, "SELECT config,revision FROM settings WHERE singleton").Scan(&data, &ver)
	if err == nil {
		err = json.Unmarshal(data, &s)
	}
	// Turning discovery off at installation level also disables the saved preference.
	if !a.cfg.NAS.DiscoverShares {
		s.AutoShares = false
		s.AutoSources = false
	}
	if err == nil && !a.validSettings(s) {
		err = errors.New("invalid_settings")
	}
	return s, ver, err
}
func event(ctx context.Context, db dbOps, who, what, link, file string, n int64, reason string) error {
	_, e := db.ExecContext(ctx, "INSERT INTO events(actor,action,link,item,amount,reason) VALUES($1,$2,$3,$4,$5,$6)", who, what, link, file, n, reason)
	return e
}
