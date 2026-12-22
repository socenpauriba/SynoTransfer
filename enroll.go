package main

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/base32"
	"encoding/base64"
	"encoding/json"
	"errors"
	"image/png"
	"slices"
	"strings"
	"time"

	"github.com/pquerna/otp/totp"
)

func enrollmentDigest(v vault, who, code string) string {
	code = strings.ToUpper(strings.NewReplacer("-", "", " ", "").Replace(code))
	return signed(v.signing, "enroll:"+who+":"+code)
}

// The CLI runs outside the server. Check the current directory and its
// existing binding before issuing a code or resetting an authenticator.
func (c Config) checkEnrollmentAccount(ctx context.Context, db dbOps, who string) error {
	inactive := errors.New("unknown, disabled or unsynchronized account")
	if c.NAS.Directory == nil {
		if m, ok := c.Team[who]; !ok || m.Disabled {
			return inactive
		}
		return nil
	}
	data, e := readDirectory(c.NAS.Directory.File)
	if e != nil {
		return e
	}
	_, ids, e := c.parseDirectory(data)
	if e != nil {
		return e
	}
	for _, u := range ids {
		if u.Name != who {
			continue
		}
		var bound bool
		if e = db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM members WHERE name=$1 AND directory_uid=$2)", who, u.UID).Scan(&bound); e != nil {
			return e
		}
		if bound {
			return nil
		}
		break
	}
	return inactive
}

// The code travels outside SynoTransfer, from an administrator to the account
// holder. It is useless without that account's NAS password.
func issueEnrollment(ctx context.Context, db dbOps, v vault, who string) (string, time.Time, error) {
	raw := base32.StdEncoding.EncodeToString(random(10))
	code := strings.Join([]string{raw[:4], raw[4:8], raw[8:12], raw[12:]}, "-")
	var until time.Time
	e := db.QueryRowContext(ctx, `UPDATE members SET enroll_code=$1,enroll_until=now()+interval '24 hours'
 WHERE name=$2 AND factor='' RETURNING enroll_until`, enrollmentDigest(v, who, code), who).Scan(&until)
	if errors.Is(e, sql.ErrNoRows) {
		return "", until, fail(409, "has_factor")
	}
	return code, until, e
}

func createEnrollment(x *request) (any, error) {
	var in struct{ User string }
	if x.read(&in) != nil {
		return nil, invalid
	}
	if _, ok := x.member(in.User); !ok {
		return nil, notFound
	}
	var code string
	var until time.Time
	err := transact(x, x.db, func(tx *sql.Tx) error {
		var e error
		if code, until, e = issueEnrollment(x, tx, x.vault, in.User); e != nil {
			return e
		}
		return event(x, tx, x.user, "enroll_code", "", "", 0, in.User)
	})
	if err != nil {
		return nil, err
	}
	return obj{"user": in.User, "code": code, "until": until}, nil
}

// Active accounts that still need a code to register their second factor.
func (a *app) unenrolled(ctx context.Context) ([]obj, error) {
	rows, e := a.db.QueryContext(ctx, `SELECT name,CASE WHEN enroll_code<>'' AND enroll_until>now() THEN enroll_until END
 FROM members WHERE factor='' ORDER BY name`)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	list := []obj{}
	for rows.Next() {
		var name string
		var until *time.Time
		if e = rows.Scan(&name, &until); e != nil {
			return nil, e
		}
		if _, ok := a.member(name); ok {
			list = append(list, obj{"name": name, "until": until})
		}
	}
	return list, rows.Err()
}

// Reveal a new authenticator secret only to someone who has both the NAS
// password and the one-time code. factor() checks and consumes the code.
func enroll(x *request) (any, error) {
	var in struct{ Challenge, Code string }
	if x.readSmall(&in) != nil || len(in.Challenge) != 43 || len(in.Code) > 40 {
		return nil, invalid
	}
	key := sha(in.Challenge)
	if !x.allowed(x, "enroll:"+key, 10, 5*time.Minute) || !x.allowed(x, "enroll_ip:"+network(x.ip()), 40, 5*time.Minute) {
		return nil, fail(429, "busy")
	}
	var out obj
	err := transact(x, x.db, func(tx *sql.Tx) error {
		var name, box string
		if e := tx.QueryRowContext(x, "SELECT name,payload FROM enrollment WHERE id=$1 AND expires>now() FOR UPDATE", key).Scan(&name, &box); e != nil {
			return fail(401, "challenge_expired")
		}
		if _, ok := x.member(name); !ok {
			return forbidden
		}
		raw, e := x.vault.open("entry:"+key, box)
		var ent entry
		if e != nil || json.Unmarshal(raw, &ent) != nil || ent.Grant.User != name {
			return forbidden
		}
		var digest string
		e = tx.QueryRowContext(x, "SELECT enroll_code FROM members WHERE name=$1 AND factor='' AND enroll_until>now()", name).Scan(&digest)
		if e != nil && !errors.Is(e, sql.ErrNoRows) {
			return e
		}
		if digest == "" || !equal(digest, enrollmentDigest(x.vault, name, in.Code)) {
			return fail(401, "bad_enrollment")
		}
		secret, e := totp.Generate(totp.GenerateOpts{Issuer: "SynoTransfer", AccountName: name, SecretSize: 20})
		if e != nil {
			return e
		}
		img, e := secret.Image(232, 232)
		if e != nil {
			return e
		}
		var buf bytes.Buffer
		if e = png.Encode(&buf, img); e != nil {
			return e
		}
		ent.Secret, ent.Code = secret.Secret(), digest
		if _, e = tx.ExecContext(x, "UPDATE enrollment SET payload=$1,expires=now()+interval '10 minutes' WHERE id=$2", x.vault.seal("entry:"+key, []byte(toJSON(ent))), key); e != nil {
			return e
		}
		out = obj{"secret": ent.Secret, "qr": "data:image/png;base64," + base64.StdEncoding.EncodeToString(buf.Bytes())}
		return nil
	})
	return out, err
}

// Tell the account holder about changes they did not necessarily make. A mail
// problem must never undo or block a sign-in.
func (a *app) securityNotice(ctx context.Context, name, kind string) {
	m, ok := a.member(name)
	if !ok || m.Email == "" {
		return
	}
	s, _, e := a.settings(ctx)
	if e != nil || !slices.Contains(a.providers(), s.Provider) {
		return
	}
	var lang string
	if a.db.QueryRowContext(ctx, "SELECT language FROM members WHERE name=$1", name).Scan(&lang) != nil {
		return
	}
	if a.queueMessage(ctx, a.db, kind+":"+id(), s.Provider, Message{Kind: kind, To: m.Email, Language: lang, Brand: s.Brand}) == nil {
		wake(a.mailWake)
	}
}

// A browser that already passed the second factor keeps its own allowance.
// Guesses made elsewhere can then never lock the account holder out.
const deviceCookie = "st_device"

func (x *request) knownDevice(user string) string {
	c, e := x.r.Cookie(deviceCookie)
	if e != nil {
		return ""
	}
	nonce, mac, ok := strings.Cut(c.Value, ".")
	if !ok || !idPattern.MatchString(nonce) || !equal(mac, signed(x.vault.signing, "device:"+user+":"+nonce)) {
		return ""
	}
	return nonce
}
func (x *request) rememberDevice(user string) {
	nonce := x.knownDevice(user)
	if nonce == "" {
		nonce = id()
	}
	_, path := x.teamCookie()
	x.cookie(deviceCookie, nonce+"."+signed(x.vault.signing, "device:"+user+":"+nonce), path, 180*86400)
}

func resetFactor(ctx context.Context, tx *sql.Tx, who string) error {
	for _, q := range []string{"UPDATE enrollment SET expires=now() WHERE name=$1",
		"UPDATE members SET factor='',last_code=0,valid_until=now(),enroll_code='',enroll_until=NULL WHERE name=$1",
		"DELETE FROM sessions WHERE name=$1"} {
		if _, e := tx.ExecContext(ctx, q, who); e != nil {
			return e
		}
	}
	return event(ctx, tx, who, "reset_factor", "", "", 0, "")
}
