package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/pquerna/otp"
	"github.com/pquerna/otp/totp"
	"synotransfer/internal/nas"
)

const sessionCookie = "st_session"

func (x *request) teamCookie() (string, string) {
	if x.cfg.singleDomain() {
		return "st_team", "/team/api/"
	}
	return sessionCookie, "/api/"
}

func (x *request) setSession(value string, life int) {
	name, path := x.teamCookie()
	x.cookie(name, value, path, life)
}

type entry struct {
	Grant  nas.Grant
	Secret string
	Code   string
}

func bootstrap(x *request) (any, error) {
	s, _, e := x.settings(x)
	if e != nil {
		return nil, e
	}
	names := map[string]string{}
	for code, lang := range x.langs {
		names[code] = lang["_name"]
	}
	info := obj{"languages": names, "default": s.Language, "version": version, "brand": s.Brand.presentation()}
	if x.cfg.singleDomain() {
		info["singleDomain"] = true
	}
	if !x.public || x.cfg.singleDomain() {
		info["mode"] = x.cfg.Mode
	}
	return info, nil
}
func login(x *request) (any, error) {
	var in struct{ User, Password, OTP string }
	if x.readSmall(&in) != nil || len(in.Password) > 512 || len(in.OTP) > 16 || in.Password == "" || !x.cfg.validLoginName(in.User) {
		return nil, invalid
	}
	source := "login:" + in.User + ":" + network(x.ip())
	if device := x.knownDevice(in.User); device != "" {
		source = "login-device:" + in.User + ":" + device
	} else if !x.allowed(x, "login:"+network(x.ip()), 30, 10*time.Minute) || !x.allowed(x, "account:"+in.User, 60, 10*time.Minute) {
		return nil, fail(429, "busy")
	}
	if _, ok := x.attempt(x, source, 5, 30*time.Second, time.Hour); !ok {
		return nil, fail(429, "too_many_attempts")
	}
	if _, ok := x.member(in.User); !ok {
		return nil, fail(401, "credentials")
	}
	select {
	case x.authSlots <- struct{}{}:
		defer func() { <-x.authSlots }()
	default:
		return nil, fail(429, "busy")
	}
	grant, err := x.store.Login(x, in.User, in.Password, in.OTP)
	in.Password = ""
	in.OTP = ""
	if errors.Is(err, nas.Denied) {
		return nil, fail(401, "credentials")
	}
	if err != nil {
		return nil, err
	}
	x.forgetAttempts(x, source)
	success := false
	defer func() {
		if !success {
			x.store.Logout(context.Background(), grant)
		}
	}()
	var existing string
	if err = x.db.QueryRowContext(x, "SELECT factor FROM members WHERE name=$1", in.User).Scan(&existing); err != nil {
		return nil, err
	}
	challenge := ticket()
	reply := obj{"challenge": challenge, "enroll": existing == ""}
	payload := x.vault.seal("entry:"+sha(challenge), []byte(toJSON(entry{Grant: grant})))
	_, err = x.db.ExecContext(x, "INSERT INTO enrollment(id,name,payload,expires) VALUES($1,$2,$3,now()+interval '5 minutes')", sha(challenge), in.User, payload)
	if err != nil {
		return nil, err
	}
	success = true
	return reply, nil
}
func validateCode(secret, code string, t time.Time) (int64, bool) {
	if len(code) != 6 {
		return 0, false
	}
	for _, diff := range []int{0, -1, 1} {
		at := t.Add(time.Duration(diff) * 30 * time.Second)
		valid, e := totp.ValidateCustom(code, secret, at, totp.ValidateOpts{Period: 30, Skew: 0, Digits: otp.DigitsSix, Algorithm: otp.AlgorithmSHA1})
		if e == nil && valid {
			return at.Unix() / 30, true
		}
	}
	return 0, false
}
func factor(x *request) (any, error) {
	var in struct{ Challenge, Code string }
	if x.readSmall(&in) != nil || len(in.Challenge) != 43 {
		return nil, invalid
	}
	key := sha(in.Challenge)
	var account string
	lookup := x.db.QueryRowContext(x, "SELECT name FROM enrollment WHERE id=$1 AND expires>now()", key).Scan(&account)
	// Count failures for the account. A new challenge does not renew them, and
	// they are kept when the transaction below rolls back.
	guard := "factor:" + account
	bucket := "factor_ip:" + network(x.ip())
	if device := x.knownDevice(account); lookup == nil && device != "" {
		guard = "factor-device:" + account + ":" + device
		bucket = guard
	}
	if !x.allowed(x, bucket, 40, 5*time.Minute) {
		return nil, fail(429, "busy")
	}
	if errors.Is(lookup, sql.ErrNoRows) {
		return nil, fail(401, "challenge_expired")
	}
	if lookup != nil {
		return nil, lookup
	}
	if !x.allowed(x, "factor:"+key, 6, 5*time.Minute) {
		return nil, fail(429, "busy")
	}
	tries, ok := x.attempt(x, guard, 5, time.Minute, time.Hour)
	if !ok {
		return nil, fail(429, "too_many_attempts")
	}
	session := ticket()
	var expired nas.Grant
	enrolled := false
	err := transact(x, x.db, func(tx *sql.Tx) error {
		var name, box string
		err := tx.QueryRowContext(x, "SELECT name,payload FROM enrollment WHERE id=$1 AND expires>now() FOR UPDATE", key).Scan(&name, &box)
		if err != nil {
			return fail(401, "challenge_expired")
		}
		if _, ok := x.member(name); !ok {
			return forbidden
		}
		raw, e := x.vault.open("entry:"+key, box)
		var entry entry
		if e != nil || json.Unmarshal(raw, &entry) != nil || entry.Grant.User != name {
			return forbidden
		}
		var factorBox, previous, approval string
		var last int64
		if e = tx.QueryRowContext(x, `SELECT factor,last_code,grant_box,CASE WHEN enroll_until>now() THEN enroll_code ELSE '' END
 FROM members WHERE name=$1 FOR UPDATE`, name).Scan(&factorBox, &last, &previous, &approval); e != nil {
			return e
		}
		if factorBox == "" && entry.Secret != "" {
			if approval == "" || !equal(approval, entry.Code) {
				return fail(401, "challenge_expired")
			}
			enrolled = true
			factorBox = x.vault.seal("totp:"+name, []byte(entry.Secret))
		} else if entry.Secret != "" || factorBox == "" {
			return fail(401, "challenge_expired")
		}
		secret, e := x.vault.open("totp:"+name, factorBox)
		if e != nil {
			return forbidden
		}
		step, ok := validateCode(string(secret), in.Code, now())
		if !ok {
			return fail(401, "bad_code")
		}
		if step <= last {
			return fail(409, "used_code")
		}
		if previous != "" {
			expired, _ = x.openGrant(name, previous)
			if expired.ID == entry.Grant.ID {
				expired = nas.Grant{}
			}
		}
		grant := x.vault.seal("grant:"+name, []byte(toJSON(entry.Grant)))
		if _, e = tx.ExecContext(x, `UPDATE members SET factor=$1,last_code=$2,grant_box=$3,valid_until=now()+$4*interval '1 hour',modified=now(),enroll_code='',enroll_until=NULL WHERE name=$5`, factorBox, step, grant, x.cfg.GrantHours, name); e != nil {
			return e
		}
		if e = resumeDeliveries(x, tx, name); e != nil {
			return e
		}
		if _, e = tx.ExecContext(x, "DELETE FROM enrollment WHERE id=$1", key); e != nil {
			return e
		}
		if _, e = tx.ExecContext(x, `INSERT INTO sessions(id,name,expires,client) VALUES($1,$2,now()+interval '12 hours',$3)`, sha(session), name, browser(x.r.UserAgent())); e != nil {
			return e
		}
		if enrolled {
			if e = event(x, tx, name, "enrolled", "", "", 0, ""); e != nil {
				return e
			}
		}
		return event(x, tx, name, "login", "", "", 0, "")
	})
	if err != nil {
		if tries == 5 && asProblem(err).code == "bad_code" {
			x.securityNotice(x, account, "factor_alert")
		}
		return nil, err
	}
	x.forgetAttempts(x, guard)
	if enrolled {
		x.securityNotice(x, account, "enrolled")
	}
	x.setSession(session, 43200)
	x.rememberDevice(account)
	wake(x.workerWake)
	if expired.ID != "" {
		x.store.Logout(x, expired)
	}
	return obj{"ok": true}, nil
}
func browser(ua string) string {
	for _, s := range []string{"Edg", "Firefox", "Chrome", "Safari"} {
		if strings.Contains(ua, s+"/") {
			return s
		}
	}
	return "Web"
}
func (x *request) authenticate() error {
	name, _ := x.teamCookie()
	c, e := x.r.Cookie(name)
	if e != nil || len(c.Value) != 43 {
		return unauthorized
	}
	x.sid = sha(c.Value)
	e = x.db.QueryRowContext(x, `SELECT name FROM sessions WHERE id=$1 AND expires>now() AND seen>now()-interval '90 minutes'`, x.sid).Scan(&x.user)
	if e != nil {
		return unauthorized
	}
	m, ok := x.member(x.user)
	if !ok {
		return unauthorized
	}
	x.admin = m.Admin
	// Status polling must not keep an unattended dashboard signed in.
	if x.r.Method == "GET" && x.r.Header.Get("X-ST-Background") == "1" {
		return nil
	}
	_, e = x.db.ExecContext(x, "UPDATE sessions SET seen=now() WHERE id=$1 AND seen<now()-interval '1 minute'", x.sid)
	return e
}
func logout(x *request) (any, error) {
	_, err := x.db.ExecContext(x, "DELETE FROM sessions WHERE id=$1", x.sid)
	x.setSession("", -1)
	event(x, x.db, x.user, "logout", "", "", 0, "")
	return obj{"ok": true}, err
}
func disconnect(x *request) (any, error) {
	var old nas.Grant
	err := transact(x, x.db, func(tx *sql.Tx) error {
		var prev string
		if e := tx.QueryRowContext(x, `SELECT grant_box FROM members WHERE name=$1 FOR UPDATE`, x.user).Scan(&prev); e != nil {
			return e
		}
		if raw, e := x.vault.open("grant:"+x.user, prev); e == nil {
			json.Unmarshal(raw, &old)
		}
		if _, e := tx.ExecContext(x, "UPDATE members SET grant_box='',valid_until=now() WHERE name=$1", x.user); e != nil {
			return e
		}
		if _, e := tx.ExecContext(x, "DELETE FROM sessions WHERE name=$1", x.user); e != nil {
			return e
		}
		if _, e := tx.ExecContext(x, "UPDATE enrollment SET expires=now() WHERE name=$1", x.user); e != nil {
			return e
		}
		return event(x, tx, x.user, "disconnect", "", "", 0, "")
	})
	if err != nil {
		return nil, err
	}
	if old.ID != "" {
		x.store.Logout(x, old)
	}
	x.setSession("", -1)
	return obj{"ok": true}, nil
}
func sessions(x *request) (any, error) {
	rows, err := x.db.QueryContext(x, `SELECT id,created,seen,expires,client FROM sessions WHERE name=$1 AND expires>now() AND seen>now()-interval '90 minutes' ORDER BY seen DESC`, x.user)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []obj{}
	for rows.Next() {
		var sid, client string
		var created, seen, expires time.Time
		if err = rows.Scan(&sid, &created, &seen, &expires, &client); err != nil {
			return nil, err
		}
		list = append(list, obj{"id": sid, "current": sid == x.sid, "client": client, "created": created, "seen": seen, "expires": expires})
	}
	return list, rows.Err()
}
func killSession(x *request) (any, error) {
	key := x.r.PathValue("sid")
	res, e := x.db.ExecContext(x, "DELETE FROM sessions WHERE id=$1 AND name=$2", key, x.user)
	if e != nil {
		return nil, e
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return nil, notFound
	}
	if key == x.sid {
		x.setSession("", -1)
	}
	return obj{"ok": true}, event(x, x.db, x.user, "session_closed", "", "", 0, "")
}
func me(x *request) (any, error) {
	settings, revision, err := x.settings(x)
	if err != nil {
		return nil, err
	}
	var until time.Time
	var lang string
	var notify bool
	if err = x.db.QueryRowContext(x, "SELECT valid_until,language,notify FROM members WHERE name=$1", x.user).Scan(&until, &lang, &notify); err != nil {
		return nil, err
	}
	m, _ := x.member(x.user)
	// Only the administration endpoint advertises configured roots. Other
	// members discover accessible paths through their personal NAS grant.
	settings.Roots, settings.Receive, settings.ExcludedSources = nil, nil, nil
	if _, _, e := x.canReceive(x, x.user, settings.Inbox, ""); e != nil {
		settings.Inbox = ""
	}
	return obj{"user": x.user, "admin": x.admin, "email": m.Email, "canPublish": m.Publish, "until": until, "language": lang, "notify": notify, "settings": settings, "settingsRevision": revision, "chunkSize": chunkSize, "sendLimit": min(settings.MaxBatch, x.cfg.Capacity)}, nil
}
func preferences(x *request) (any, error) {
	var p struct {
		Language string
		Notify   bool
	}
	if x.read(&p) != nil || !x.hasLang(p.Language) {
		return nil, invalid
	}
	_, e := x.db.ExecContext(x, "UPDATE members SET language=$1,notify=$2 WHERE name=$3", p.Language, p.Notify, x.user)
	return obj{"ok": true}, e
}
func (x *request) authorize(receipts bool) error {
	if !idPattern.MatchString(x.id()) {
		return notFound
	}
	c, err := x.r.Cookie("st_guest")
	if err != nil || len(c.Value) != 43 {
		return unauthorized
	}
	x.visitor = sha(c.Value)
	var revision int64
	if e := x.db.QueryRowContext(x, "SELECT email,revision FROM visitors WHERE id=$1 AND link=$2 AND expires>now()", x.visitor, x.id()).Scan(&x.email, &revision); e != nil {
		return unauthorized
	}
	x.link, err = getLink(x, x.db, x.id(), false)
	if err != nil {
		return gone
	}
	if revision != x.link.Revision || (!receipts && !x.link.live()) {
		return gone
	}
	if !receipts {
		if _, ok := x.member(x.link.Owner); !ok {
			return gone
		}
		s, _, e := x.settings(x)
		if e != nil {
			return e
		}
		if !slices.Contains(s.Policies[x.link.Kind].Allowed, x.link.Opt.Protection) {
			return gone
		}
	}
	return nil
}
