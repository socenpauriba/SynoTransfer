package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"synotransfer/internal/nas"
)

func events(x *request) (any, error) {
	limit := min(5000, max(1, valueInt(x.r.URL.Query(), "limit", 150)))
	rows, e := x.db.QueryContext(x, `SELECT ev.occurred,ev.actor,ev.action,ev.link,ev.item,ev.amount,ev.reason,CASE WHEN l.owner=$2 THEN COALESCE(l.options->>'title','') ELSE '' END,COALESCE(l.owner=$2,false)
 FROM events ev LEFT JOIN links l ON ev.link=l.id
 WHERE ($1 OR l.owner=$2 OR ev.actor=$2) AND ($3='' OR ev.link=$3) ORDER BY ev.id DESC LIMIT $4`, x.admin, x.user, x.r.URL.Query().Get("link"), limit)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	list := []obj{}
	for rows.Next() {
		var t time.Time
		var user, op, id, f, reason, title string
		var n int64
		var owned bool
		if e = rows.Scan(&t, &user, &op, &id, &f, &n, &reason, &title, &owned); e != nil {
			return nil, e
		}
		list = append(list, obj{"date": t, "user": user, "action": op, "link": id, "item": f, "amount": n, "reason": reason, "title": title, "owned": owned})
	}
	return list, rows.Err()
}
func adminInfo(x *request) (any, error) {
	st, rev, e := x.settings(x)
	if e != nil {
		return nil, e
	}
	files, e := collectFiles(x, x.db, "state IN ('pending','uncertain','error') AND NOT purged AND link IN (SELECT id FROM links WHERE kind='request')")
	if e != nil {
		return nil, e
	}

	// Administrators need the application role AND access at the destination.
	// Keep an aggregate count when the NAS cannot attest to that access.
	visible := make([]File, 0, len(files))
	contexts := map[string]obj{}
	checked := map[string]bool{}
	for _, f := range files {
		if !checked[f.Link] {
			checked[f.Link] = true
			l, err := getLink(x, x.db, f.Link, false)
			if err == nil {
				if _, _, err = x.canReceive(x, x.user, l.Opt.Destination, l.Opt.DestinationID); err == nil {
					contexts[f.Link] = obj{"title": l.Opt.Title, "destination": l.Opt.Destination}
				}
			}
		}
		if contexts[f.Link] != nil {
			visible = append(visible, f)
		}
	}
	rows, e := x.db.QueryContext(x, `SELECT o.id,o.kind,o.provider,o.status,o.created,o.attempts,
  o.status='captured' AND o.payload<>'' AND (o.link='' OR EXISTS(SELECT 1 FROM links l WHERE l.id=o.link AND l.owner=$1)) AND (o.kind<>'code' OR ($2 AND o.created>now()-interval '10 minutes'))
 FROM outbox o ORDER BY o.created DESC LIMIT 100`, x.user, x.localMail())
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	mails := []obj{}
	for rows.Next() {
		var key, kind, provider, status string
		var created time.Time
		var attempts int
		var preview bool
		if e = rows.Scan(&key, &kind, &provider, &status, &created, &attempts, &preview); e != nil {
			return nil, e
		}
		mails = append(mails, obj{"id": key, "kind": kind, "provider": provider, "status": status, "created": created, "attempts": attempts, "preview": preview})
	}
	return obj{"settings": st, "revision": rev, "limits": x.cfg.NAS.Roots, "capacity": x.cfg.Capacity, "pending": visible, "pendingLinks": contexts, "restricted": len(files) - len(visible), "providers": x.providers(), "mail": mails, "from": x.cfg.Mail.From}, rows.Err()
}
func updateAdmin(x *request) (any, error) {
	var in struct {
		Settings Settings
		Revision int
	}
	if x.read(&in) != nil || !x.validSettings(in.Settings) {
		return nil, invalid
	}
	old, rev, e := x.settings(x)
	if e != nil {
		return nil, e
	}
	if rev != in.Revision {
		return nil, fail(409, "policy_changed")
	}
	if !x.canUseBrand(x, in.Settings.Brand, old.Brand, x.user) {
		return nil, forbidden
	}
	if in.Settings.Inbox != old.Inbox {
		g, e := x.grant(x, x.user)
		if e != nil {
			return nil, e
		}
		n, e := x.store.Stat(x, g, in.Settings.Inbox)
		if e != nil || !n.Dir || !n.Write {
			return nil, forbidden
		}
		svc, r, e := x.checkService(x, in.Settings.Inbox)
		if e != nil || !r.Dir || !r.Write || n.Identity != r.Identity {
			return nil, forbidden
		}
		for _, grant := range []nas.Grant{g, svc} {
			if err := x.store.CanCreate(x, grant, r.Path, "ST-"+id()+".check"); err != nil {
				return nil, err
			}
		}
	}
	err := transact(x, x.db, func(tx *sql.Tx) error {
		ret, e := tx.ExecContext(x, `UPDATE settings SET config=$1,revision=revision+1 WHERE singleton AND revision=$2`, toJSON(in.Settings), in.Revision)
		if e != nil {
			return e
		}
		if n, _ := ret.RowsAffected(); n != 1 {
			return fail(409, "policy_changed")
		}
		return event(x, tx, x.user, "settings", "", "", int64(rev+1), "")
	})
	return obj{"revision": rev + 1}, err
}
func resolve(x *request) (any, error) {
	key := x.r.PathValue("file")
	if !x.admin || !idPattern.MatchString(key) {
		return nil, forbidden
	}
	var in struct{ Action string }
	if x.read(&in) != nil || (in.Action != "approve" && in.Action != "check") {
		return nil, invalid
	}
	f, e := scanFile(x.db.QueryRowContext(x, "SELECT "+fileColumns+" FROM files WHERE id=$1", key))
	if e != nil {
		return nil, e
	}
	if f.Purged || f.Position != f.Size || f.State != "pending" && f.State != "uncertain" {
		return nil, fail(409, "locked")
	}
	l, e := getLink(x, x.db, f.Link, false)
	if e != nil || l.Kind != "request" {
		return nil, forbidden
	}
	if _, _, e = x.canReceive(x, x.user, l.Opt.Destination, l.Opt.DestinationID); e != nil {
		return nil, e
	}
	e = transact(x, x.db, func(tx *sql.Tx) error {
		var r sql.Result
		var err error
		if in.Action == "approve" && f.State == "pending" && !f.Attempted {
			r, err = tx.ExecContext(x, `UPDATE files SET approver=$1,state='verifying',reason='',retry_at=now(),changed=now(),retries=0,notified=false,warned=NULL,pending_since=NULL
   WHERE id=$2 AND state='pending' AND NOT attempted AND NOT purged`, x.user, f.ID)
		} else if in.Action == "check" && f.State == "uncertain" && f.Attempted {
			r, err = tx.ExecContext(x, "UPDATE files SET retry_at=now() WHERE id=$1 AND state='uncertain' AND attempted AND NOT purged", f.ID)
		} else {
			return fail(409, "locked")
		}
		if err != nil {
			return err
		}
		if n, _ := r.RowsAffected(); n != 1 {
			return fail(409, "locked")
		}
		return event(x, tx, x.user, "resolve_"+in.Action, l.ID, f.ID, 0, "")
	})
	if e == nil {
		wake(x.workerWake)
	}
	return obj{"ok": true}, e
}
func metrics(x *request) (any, error) {
	var total, remaining, files, queue, waiting int64
	e := x.db.QueryRowContext(x, `SELECT COALESCE(sum(size) FILTER(WHERE reserved),0),COALESCE(sum(size-position) FILTER(WHERE reserved),0),count(*),
 count(*) FILTER(WHERE state IN('verifying','delivering')),count(*) FILTER(WHERE state IN('pending','uncertain')) FROM files WHERE NOT purged`).
		Scan(&total, &remaining, &files, &queue, &waiting)
	return obj{"free": diskFree(x.cfg.Staging), "floor": x.cfg.MinFree, "capacity": x.cfg.Capacity, "reserved": total, "remaining": remaining, "files": files,
		"queue": queue, "pending": waiting, "streams": len(x.slots), "concurrency": cap(x.slots), "workers": x.cfg.Workers}, e
}

func (a *app) maintain(ctx context.Context) {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for ctx.Err() == nil {
		a.cleanup(ctx)
		select {
		case <-ticker.C:
		case <-ctx.Done():
			return
		}
	}
}
func (a *app) cleanup(ctx context.Context) error {
	if !a.updates.begin() {
		return nil
	}
	defer a.updates.end()
	s, _, e := a.settings(ctx)
	if e != nil {
		return e
	}
	_, e = a.db.ExecContext(ctx, `UPDATE links SET state='expired' WHERE state IN('active','draft') AND expires<=now();
 UPDATE files SET state=CASE WHEN attempted THEN 'uncertain' ELSE 'verifying' END,retry_at=now() WHERE state='delivering' AND lease_until<now();
 UPDATE files SET reserved=false WHERE state='uploading' AND position=0 AND reserved AND changed<now()-interval '30 minutes'
   AND NOT purged AND link IN (SELECT id FROM links WHERE kind='request');
 UPDATE files SET state='pending',notified=false,changed=now(),pending_since=now(),warned=NULL
   WHERE state='error' AND position=size AND reason='offline' AND NOT attempted AND NOT purged
   AND link IN (SELECT id FROM links WHERE kind='request' AND state IN ('expired','revoked'));
 UPDATE files SET state='expired',changed=now() WHERE state IN ('ready','uploading','error') AND NOT attempted AND NOT purged AND link IN
   (SELECT id FROM links WHERE state IN ('expired','revoked'));
 UPDATE files SET state='cancelled',reason='idle',changed=now() WHERE state='uploading' AND changed<now()-interval '7 days';
 DELETE FROM sessions WHERE expires<=now() OR seen<now()-interval '90 minutes';
 DELETE FROM counters WHERE expires<now();DELETE FROM challenges WHERE expires<now();DELETE FROM visitors WHERE expires<now();
 UPDATE outbox SET payload='' WHERE status IN ('failed','uncertain','captured','accepted','delivered') AND ((kind='code' AND created<now()-interval '10 minutes') OR created<now()-interval '30 days');
 DELETE FROM events WHERE occurred<now()-interval '180 days'`)
	if e != nil {
		return e
	}
	a.revokeStale(ctx)
	// Retrying notification dispatch is idempotent. An unknown NAS result is never auto-deleted.
	toNotify, e := collectFiles(ctx, a.db, `(state IN ('pending','uncertain','saved') AND NOT notified)
 OR (state='pending' AND NOT purged AND warned IS NULL AND pending_since<=now()-$1*interval '1 day'+interval '1 day')`, s.KeepDays)
	if e != nil {
		return e
	}
	for _, f := range toNotify {
		a.fileNotice(ctx, f)
		if f.State == "pending" && f.Pending != nil && now().Sub(*f.Pending) >= time.Duration(s.KeepDays-1)*24*time.Hour {
			if a.warn(ctx, f) == nil {
				a.db.ExecContext(ctx, "UPDATE files SET warned=now() WHERE id=$1 AND warned IS NULL AND state='pending'", f.ID)
			}
		}
	}
	if s.AutoDelete {
		_, e = a.db.ExecContext(ctx, `UPDATE files SET state='expired',reason='retention',changed=now()
    WHERE state='pending' AND NOT attempted AND NOT purged AND warned<now()-interval '24 hours'
    AND pending_since<now()-$1*interval '1 day' AND lease_until IS NULL`, s.KeepDays)
		if e != nil {
			return e
		}
	}
	rows, e := a.db.QueryContext(ctx, "SELECT id FROM files WHERE state IN ('saved','expired','cancelled') AND NOT purged LIMIT 500")
	if e != nil {
		return e
	}
	var ids []string
	for rows.Next() {
		var key string
		if e = rows.Scan(&key); e != nil {
			rows.Close()
			return e
		}
		ids = append(ids, key)
	}
	rows.Close()
	for _, key := range ids {
		if e = a.purge(ctx, key); e != nil && !errors.Is(e, sql.ErrNoRows) {
			return e
		}
	}
	return nil
}
func (a *app) revokeStale(ctx context.Context) {
	rows, e := a.db.QueryContext(ctx, "DELETE FROM enrollment WHERE expires<=now() RETURNING id,payload")
	if e == nil {
		var list []nas.Grant
		for rows.Next() {
			var key, box string
			if rows.Scan(&key, &box) == nil {
				raw, e := a.vault.open("entry:"+key, box)
				var ent entry
				if e == nil && json.Unmarshal(raw, &ent) == nil {
					list = append(list, ent.Grant)
				}
			}
		}
		rows.Close()
		for _, g := range list {
			a.store.Logout(ctx, g)
		}
	}
	rows, e = a.db.QueryContext(ctx, "SELECT name,grant_box FROM members WHERE grant_box<>'' AND valid_until<=now()")
	if e != nil {
		return
	}
	defer rows.Close()
	for rows.Next() {
		var user, box string
		if rows.Scan(&user, &box) != nil {
			continue
		}
		prev, e := a.vault.open("grant:"+user, box)
		var g nas.Grant
		if e == nil && json.Unmarshal(prev, &g) == nil {
			a.store.Logout(ctx, g)
		}
		a.db.ExecContext(ctx, "UPDATE members SET grant_box='' WHERE name=$1 AND grant_box=$2", user, box)
	}
}
