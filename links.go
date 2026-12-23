package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"synotransfer/internal/nas"
)

type linkInput struct {
	Key              string  `json:"key"`
	Kind             string  `json:"kind"`
	Options          Options `json:"options"`
	Password         string  `json:"password"`
	SettingsRevision int     `json:"settingsRevision"`
}

func (l *Link) setLifetime(start time.Time, days int) {
	l.Opt.Days = days
	l.Expires = nil
	if days > 0 {
		until := start.AddDate(0, 0, days)
		l.Expires = &until
	}
}

func createLink(x *request) (any, error) {
	var in linkInput
	// A missing or null duration must never implicitly request a permanent link.
	in.Options.Days = -1
	if x.read(&in) != nil || in.Key != "" && !idPattern.MatchString(in.Key) {
		return nil, invalid
	}
	s, version, err := x.settings(x)
	if err != nil {
		return nil, err
	}
	if version != in.SettingsRevision {
		return nil, fail(409, "policy_changed")
	}
	if (len(in.Options.Emails) > 0 || in.Options.Protection == "email") && s.Provider == "capture" && !x.localMail() {
		return nil, fail(400, "mailUnavailable")
	}
	if !x.optionsValid(in.Kind, &in.Options, s) || !x.canUseBrand(x, in.Options.Brand, s.Brand, x.user) {
		return nil, invalid
	}
	l := Link{ID: id(), Owner: x.user, Kind: in.Kind, State: "active", Opt: in.Options, Created: now(), Revision: 1, EditVersion: 1}
	requestDigest := ""
	if in.Key != "" {
		l.ID = sha(signed(x.vault.signing, "create:"+x.user+":"+in.Key))[:32]
		requestDigest = signed(x.vault.signing, "link_request:"+toJSON(in))
	}
	l.Opt.DestinationID = ""
	l.setLifetime(l.Created, l.Opt.Days)
	if in.Options.Protection == "password" {
		if len(in.Password) < 10 || len(in.Password) > 256 {
			return nil, fail(400, "weak_password")
		}
		select {
		case x.authSlots <- struct{}{}:
			l.Password = passwordHash(in.Password)
			<-x.authSlots
		default:
			return nil, fail(429, "busy")
		}
	} else if in.Password != "" {
		return nil, invalid
	}
	manifest := Manifest{}
	switch in.Kind {
	case "send":
		l.State = "draft"
		l.Opt.MaxBatch = min(l.Opt.MaxBatch, x.cfg.Capacity)
	case "request":
		if l.Opt.Destination == "" {
			l.Opt.Destination = s.Inbox
		}
		_, node, e := x.canReceive(x, x.user, l.Opt.Destination, "")
		if e != nil {
			return nil, e
		}
		l.Opt.DestinationID = node.Identity
	case "share":
		manifest, err = x.initialManifest(x, l)
		if err != nil {
			return nil, err
		}
	default:
		return nil, invalid
	}
	err = transact(x, x.db, func(tx *sql.Tx) error {
		var current int
		if e := tx.QueryRowContext(x, "SELECT revision FROM settings WHERE singleton FOR SHARE").Scan(&current); e != nil {
			return e
		}
		if current != version {
			return fail(409, "policy_changed")
		}
		result, e := tx.ExecContext(x, `INSERT INTO links(id,owner,kind,state,options,password,manifest,created,expires,request_digest) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10) ON CONFLICT (id) DO NOTHING`,
			l.ID, l.Owner, l.Kind, l.State, toJSON(l.Opt), l.Password, toJSON(manifest), l.Created, l.Expires, requestDigest)
		if e != nil {
			return e
		}
		if n, _ := result.RowsAffected(); n == 0 {
			var match bool
			if err := tx.QueryRowContext(x, "SELECT owner=$1 AND request_digest=$2 FROM links WHERE id=$3", x.user, requestDigest, l.ID).Scan(&match); err != nil {
				return err
			}
			if !match || requestDigest == "" {
				return fail(409, "request_changed")
			}
			l, e = getLink(x, tx, l.ID, false)
			return e
		}
		if l.live() {
			if e = x.invite(x, tx, l, s.Provider); e != nil {
				return e
			}
		}
		return event(x, tx, x.user, "created", l.ID, "", 0, l.Kind)
	})
	if l.live() {
		l.URL = x.linkURL(l)
	}
	wake(x.mailWake)
	return l, err
}
func links(x *request) (any, error) {
	rows, e := x.db.QueryContext(x, "SELECT "+linkColumns+" FROM links WHERE owner=$1 ORDER BY created DESC LIMIT 1000", x.user)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	list := []Link{}
	for rows.Next() {
		l, e := scanLink(rows)
		if e != nil {
			return nil, e
		}
		if l.live() {
			l.URL = x.linkURL(l)
		}
		list = append(list, l)
	}
	return list, rows.Err()
}
func (x *request) canInspect(l Link) bool {
	if l.Owner == x.user {
		return true
	}
	if !x.admin || l.Kind != "request" {
		return false
	}
	_, _, err := x.canReceive(x, x.user, l.Opt.Destination, l.Opt.DestinationID)
	return err == nil
}
func linkDetails(x *request) (any, error) {
	l, e := getLink(x, x.db, x.id(), false)
	if e != nil || !x.canInspect(l) {
		return nil, notFound
	}
	batch := x.r.URL.Query().Get("batch")
	if batch != "" && (l.Kind != "request" || x.user != l.Owner || !idPattern.MatchString(batch)) {
		return nil, notFound
	}
	var watch string
	if l.Owner == x.user && l.Kind == "request" {
		// Avoid resending form data and receipts to an unchanged open panel.
		// Sum timestamps so a transaction that finishes out of order also
		// changes the token. Never use a poll token for authorization.
		var version string
		e = x.db.QueryRowContext(x, `SELECT concat(count(*),':',COALESCE(sum(extract(epoch FROM changed)),0),':',COALESCE(sum(position),0))
 FROM files WHERE link=$1 AND ($2='' OR batch=$2)`, l.ID, batch).Scan(&version)
		if e != nil {
			return nil, e
		}
		watch = sha(toJSON([]any{l.ID, batch, l.State, l.EditVersion, l.Uses, l.Visits, version}))
		if watch == x.r.URL.Query().Get("watch") {
			return obj{"unchanged": true}, nil
		}
	}
	if l.live() && l.Owner == x.user {
		l.URL = x.linkURL(l)
	}
	all, e := collectFiles(x, x.db, "link=$1 AND ($2='' OR batch=$2)", l.ID, batch)
	if e != nil {
		return nil, e
	}
	batches := []obj{}
	if l.Kind == "request" {
		rows, e := x.db.QueryContext(x, "SELECT id,fields,created FROM batches WHERE link=$1 AND ($2='' OR id=$2) ORDER BY created DESC LIMIT 1000", l.ID, batch)
		if e != nil {
			return nil, e
		}
		defer rows.Close()
		for rows.Next() {
			var key string
			var data []byte
			var date time.Time
			if e = rows.Scan(&key, &data, &date); e != nil {
				return nil, e
			}
			var form FormFields
			if e = json.Unmarshal(data, &form); e != nil {
				return nil, e
			}
			batches = append(batches, obj{"id": key, "fields": form, "created": date})
		}
		if e = rows.Err(); e != nil {
			return nil, e
		}
	}
	if batch != "" && len(batches) == 0 {
		return nil, notFound
	}
	return obj{"link": l, "files": all, "batches": batches, "watch": watch}, nil
}
func manageLink(x *request) (any, error) {
	var v struct {
		Action         string
		Days           *int
		Notify         *bool
		Title, Message string
		Brand          *Brand
		Revision       int64
	}
	if x.read(&v) != nil {
		return nil, invalid
	}
	s, rev, e := x.settings(x)
	if e != nil {
		return nil, e
	}
	var l Link
	e = transact(x, x.db, func(tx *sql.Tx) error {
		var err error
		l, err = getLink(x, tx, x.id(), true)
		if err != nil {
			return err
		}
		if l.Owner != x.user && !(x.admin && v.Action == "revoke") {
			return forbidden
		}
		if v.Revision != l.EditVersion {
			return fail(409, "changed")
		}
		policy := s.Policies[l.Kind]
		if v.Action != "revoke" {
			var current int
			if e := tx.QueryRowContext(x, "SELECT revision FROM settings WHERE singleton FOR SHARE").Scan(&current); e != nil {
				return e
			}
			if current != rev || !slices.Contains(policy.Allowed, l.Opt.Protection) {
				return fail(409, "policy_changed")
			}
		}
		switch v.Action {
		case "publish":
			if l.Kind != "send" || l.State != "draft" || l.Expires != nil && !now().Before(*l.Expires) {
				return invalid
			}
			var n int
			if err = tx.QueryRowContext(x, "SELECT count(*) FROM files WHERE link=$1 AND state='ready' AND NOT purged", l.ID).Scan(&n); err != nil {
				return err
			}
			if n != l.Opt.Expected || n == 0 {
				return fail(409, "incomplete")
			}
			if !x.optionsValid(l.Kind, &l.Opt, s) {
				return fail(409, "policy_changed")
			}
			l.State = "active"
			if err = x.invite(x, tx, l, s.Provider); err != nil {
				return err
			}
		case "revoke":
			l.State = "revoked"
			if _, err = tx.ExecContext(x, "UPDATE outbox SET status='expired',payload='' WHERE link=$1 AND kind IN ('invite','code') AND status='queued'", l.ID); err != nil {
				return err
			}
		case "extend":
			if !l.live() || v.Days == nil || !policy.allowsDays(*v.Days) {
				return invalid
			}
			l.setLifetime(now(), *v.Days)
		case "edit":
			if !l.live() || !single(v.Title, 140) || v.Title == "" || !clean(v.Message, 2400) {
				return invalid
			}
			l.Opt.Title = v.Title
			l.Opt.Message = v.Message
			if v.Notify != nil && l.Kind == "request" {
				l.Opt.Notify = *v.Notify
			}
			if v.Brand != nil {
				if !v.Brand.valid() || !x.canUseBrand(x, *v.Brand, s.Brand, x.user) {
					return invalid
				}
				l.Opt.Brand = *v.Brand
			}
		default:
			return invalid
		}
		// Visitors keep their receipts after non-security edits. Revocation is checked on every data request.
		l.EditVersion++
		if _, err = tx.ExecContext(x, "UPDATE links SET state=$1,options=$2,expires=$3,changed=now(),edit_version=edit_version+1 WHERE id=$4", l.State, toJSON(l.Opt), l.Expires, l.ID); err != nil {
			return err
		}
		return event(x, tx, x.user, v.Action, l.ID, "", 0, "")
	})
	if e != nil {
		return nil, e
	}
	if l.live() && l.Owner == x.user {
		l.URL = x.linkURL(l)
	}
	wake(x.mailWake)
	return l, nil
}
func browse(x *request) (any, error) {
	q := x.r.URL.Query()
	p := q.Get("path")
	search := strings.ToLower(q.Get("q"))
	if len(search) > 200 {
		return nil, invalid
	}
	dirOnly := q.Get("mode") == "receive"
	var st Settings
	var err error
	if dirOnly {
		st, err = x.storageSettings(x, p)
	} else {
		st, _, err = x.settings(x)
	}
	if err != nil {
		return nil, err
	}
	g, err := x.grant(x, x.user)
	if err != nil {
		return nil, err
	}
	var ac sourceAccess
	if !dirOnly {
		if m, ok := x.member(x.user); !ok || !m.Publish {
			st.AutoSources = false
		}
		ac, err = x.resolveSources(x, st, g, []string{p})
		if err != nil {
			return nil, err
		}
	}
	list := []obj{}
	next := -1
	var writable bool
	show := func(n nas.Node) {
		if !n.Read || dirOnly && !n.Dir || search != "" && !strings.Contains(strings.ToLower(n.Name), search) {
			return
		}
		if dirOnly {
			if (!n.Write && !x.sharedInbox(st, n.Path)) || !nas.Allowed(n.Path, st.Receive) {
				return
			}
			_, svc, e := x.checkService(x, n.Path)
			if e != nil || !svc.Dir || !svc.Write || svc.Identity != n.Identity {
				return
			}
		}
		list = append(list, obj{"name": n.Name, "path": n.Path, "dir": n.Dir, "write": n.Write, "size": n.Size, "modified": n.Modified})
	}
	if p == "" {
		roots := st.Roots
		if dirOnly {
			roots = st.Receive
		}
		for _, root := range roots {
			n, e := x.store.Stat(x, g, root)
			if e == nil {
				show(n)
			} else if errors.Is(e, nas.Expired) || errors.Is(e, nas.Offline) {
				return nil, e
			}
		}
		if len(ac.extra) != 0 {
			members, err := x.readableNodes(x, ac.memberGrant, ac.extra)
			if err != nil {
				return nil, err
			}
			var nodes []nas.Node
			for _, root := range ac.extra {
				if n, ok := members[root]; ok && n.Dir {
					nodes = append(nodes, n)
				}
			}
			visible, err := ac.shared(x, nodes)
			if err != nil {
				return nil, err
			}
			for _, n := range visible {
				show(n)
			}
		}
	} else {
		if dirOnly {
			if !nas.Allowed(p, st.Receive) {
				return nil, forbidden
			}
			if _, _, err = x.canReceive(x, x.user, p, ""); err != nil {
				return nil, err
			}
			writable = true
		} else {
			folder, e := ac.stat(x, p)
			if errors.Is(e, nas.Expired) || errors.Is(e, nas.Offline) {
				return nil, e
			}
			if e != nil || !folder.Dir || !folder.Read {
				return nil, forbidden
			}
		}
		offset := valueInt(q, "offset", 0)
		if offset < 0 || offset > 1000000 {
			return nil, invalid
		}
		var page []nas.Node
		var total int
		if dirOnly {
			page, total, err = x.store.List(x, g, p, offset, 100)
		} else {
			page, total, err = ac.list(x, p, offset, 100)
		}
		if err != nil {
			return nil, err
		}
		for _, child := range page {
			show(child)
		}
		if offset+100 < total {
			next = offset + 100
		}
	}
	return obj{"nodes": list, "path": p, "canReceive": writable, "next": next}, nil
}
func valueInt(q url.Values, key string, d int) int {
	n, e := strconv.Atoi(q.Get(key))
	if e != nil {
		return d
	}
	return n
}
func (a *app) linkOK(ctx context.Context, l Link) bool {
	if !l.live() {
		return false
	}
	if _, ok := a.member(l.Owner); !ok {
		return false
	}
	s, _, e := a.settings(ctx)
	return e == nil && slices.Contains(s.Policies[l.Kind].Allowed, l.Opt.Protection)
}
