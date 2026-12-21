package main

import (
	"crypto/rand"
	"database/sql"
	"fmt"
	"math/big"
	"slices"
	"strings"
	"time"
)

func accessLink(x *request) (any, error) {
	var in struct{ ID, Secret, Password, Email, Code, Challenge, Action string }
	if x.readSmall(&in) != nil || !idPattern.MatchString(in.ID) || len(in.Secret) != 43 || !equal(in.Secret, signed(x.vault.signing, "link:"+in.ID)) {
		return nil, gone
	}
	if !x.allowed(x, "entry:"+in.ID+":"+network(x.ip()), 100, 10*time.Minute) {
		return nil, fail(429, "busy")
	}
	l, e := getLink(x, x.db, in.ID, false)
	if e != nil || !x.linkOK(x, l) {
		return nil, gone
	}
	auth := func() obj {
		return obj{"requires": l.Opt.Protection, "language": l.Opt.Language, "brand": l.Opt.Brand.presentation()}
	}
	// An already verified browser can reopen its own contribution without
	// issuing another email or spending another allowed download.
	if c, e := x.r.Cookie("st_guest"); e == nil && len(c.Value) == 43 {
		var ok bool
		e = x.db.QueryRowContext(x, "SELECT EXISTS(SELECT 1 FROM visitors WHERE id=$1 AND link=$2 AND revision=$3 AND expires>now())", sha(c.Value), l.ID, l.Revision).Scan(&ok)
		if e == nil && ok {
			return obj{"ok": true}, nil
		}
	}
	address := ""
	switch l.Opt.Protection {
	case "open":
	case "password":
		if in.Password == "" {
			return auth(), nil
		}
		// The second limit bounds guesses that arrive from many addresses.
		if !x.allowed(x, "password:"+l.ID+":"+network(x.ip()), 10, 10*time.Minute) || !x.allowed(x, "password-link:"+l.ID, 300, time.Hour) {
			return nil, fail(429, "busy")
		}
		select {
		case x.authSlots <- struct{}{}:
		default:
			return nil, fail(429, "busy")
		}
		valid := matches(l.Password, in.Password)
		<-x.authSlots
		if !valid {
			return nil, fail(401, "wrong_password")
		}
	case "email":
		if in.Action == "" {
			return auth(), nil
		}
		address = strings.ToLower(strings.TrimSpace(in.Email))
		if !validEmail(address) {
			return nil, invalid
		}
		if in.Action == "code" {
			if !x.allowed(x, "code:"+l.ID+":"+address, 4, time.Hour) || !x.allowed(x, "code-ip:"+network(x.ip()), 30, time.Hour) {
				return nil, fail(429, "busy")
			}
			challenge := ticket()
			if slices.Contains(l.Opt.Emails, address) {
				n, e := rand.Int(rand.Reader, big.NewInt(1000000))
				if e != nil {
					return nil, e
				}
				code := fmt.Sprintf("%06d", n.Int64())
				s, _, e := x.settings(x)
				if e != nil {
					return nil, e
				}
				e = transact(x, x.db, func(tx *sql.Tx) error {
					_, e := tx.ExecContext(x, `INSERT INTO challenges(id,link,email,code,expires) VALUES($1,$2,$3,$4,now()+interval '10 minutes')`,
						sha(challenge), l.ID, address, signed(x.vault.signing, "otp:"+challenge+":"+code))
					if e != nil {
						return e
					}
					return x.queueMessage(x, tx, "code:"+sha(challenge), s.Provider, Message{Kind: "code", Link: l.ID, To: address, Language: l.Opt.Language, Brand: l.Opt.Brand, Code: code})
				})
				if e != nil {
					return nil, e
				}
				wake(x.mailWake)
			}
			step := auth()
			step["challenge"] = challenge
			return step, nil
		}
		if in.Action != "verify" || len(in.Code) != 6 || len(in.Challenge) != 43 {
			return nil, fail(401, "bad_code")
		}
		var digest string
		err := x.db.QueryRowContext(x, `UPDATE challenges SET attempts=attempts+1 WHERE id=$1 AND link=$2 AND email=$3 AND expires>now() AND attempts<5 RETURNING code`, sha(in.Challenge), l.ID, address).Scan(&digest)
		if err != nil || !equal(digest, signed(x.vault.signing, "otp:"+in.Challenge+":"+in.Code)) {
			return nil, fail(401, "bad_code")
		}
		result, err := x.db.ExecContext(x, "DELETE FROM challenges WHERE id=$1 AND expires>now()", sha(in.Challenge))
		if err != nil {
			return nil, err
		}
		if count, _ := result.RowsAffected(); count != 1 {
			return nil, fail(401, "bad_code")
		}
	default:
		return nil, forbidden
	}
	secret := ticket()
	days := 7
	if l.Kind != "request" {
		days = 1
	}
	e = transact(x, x.db, func(tx *sql.Tx) error {
		result, e := tx.ExecContext(x, "UPDATE links SET visits=visits+1 WHERE id=$1 AND state='active' AND (expires>now() OR expires IS NULL) AND revision=$2", l.ID, l.Revision)
		if e != nil {
			return e
		}
		if n, _ := result.RowsAffected(); n != 1 {
			return gone
		}
		_, e = tx.ExecContext(x, "INSERT INTO visitors(id,link,email,revision,expires) VALUES($1,$2,$3,$4,now()+$5*interval '1 day')", sha(secret), l.ID, address, l.Revision, days)
		if e != nil {
			return e
		}
		return event(x, tx, "", "visit", l.ID, "", 0, "")
	})
	if e != nil {
		return nil, e
	}
	x.cookie("st_guest", secret, "/api/l/"+l.ID+"/", days*86400)
	return obj{"ok": true}, nil
}

type downloadEntry struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Size     int64  `json:"size"`
	Stamp    string `json:"stamp"`
	original *Original
	received *File
}

func (x *request) downloadEntries() ([]downloadEntry, error) {
	result := []downloadEntry{}
	if x.link.Kind == "send" {
		files, e := collectFiles(x, x.db, "link=$1 AND state='ready' AND NOT purged", x.id())
		if e != nil {
			return nil, e
		}
		if len(files) != x.link.Opt.Expected {
			return nil, gone
		}
		for _, f := range files {
			result = append(result, downloadEntry{ID: f.ID, Name: f.Name, Size: f.Size, Stamp: f.Digest})
		}
	} else if x.link.Kind == "share" {
		files, _, e := x.refresh(x, x.link, nil)
		if e != nil {
			return nil, e
		}
		for _, f := range files {
			result = append(result, downloadEntry{ID: f.ID, Name: f.Name, Size: f.Size, Stamp: f.stamp(), original: &f})
		}
	} else {
		return nil, forbidden
	}
	return result, nil
}
func viewLink(x *request) (any, error) {
	l := x.link
	o := l.Opt
	out := obj{"kind": l.Kind, "title": o.Title, "message": o.Message, "brand": o.Brand, "language": o.Language, "expires": l.Expires}
	if l.Kind == "request" {
		s, _, e := x.settings(x)
		if e != nil {
			return nil, e
		}
		out["form"] = obj{"fields": o.Fields, "verifiedEmail": x.email, "receipt": o.Receipt, "maxFile": min(s.MaxFile, o.MaxFile),
			"maxBatch": min(s.MaxBatch, o.MaxBatch), "maxFiles": min(s.MaxFiles, o.MaxFiles), "extensions": o.Extensions, "chunkSize": chunkSize,
			"closed": l.requestsClosed()}
	} else {
		// Listing a shared folder queries the NAS. Downloads have their own limit.
		if x.public && l.Kind == "share" && !x.allowed(x, "listing:"+x.visitor, 60, 10*time.Minute) {
			return nil, fail(429, "busy")
		}
		entries, e := x.downloadEntries()
		if e != nil {
			return nil, e
		}
		out["files"] = entries
		out["zipStamp"] = zipSig(entries)
	}
	return out, nil
}

func (l Link) requestsClosed() bool {
	return l.Kind == "request" && l.Opt.MaxUses > 0 && l.Uses >= l.Opt.MaxUses
}
