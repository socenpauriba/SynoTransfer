package main

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path"
	"strings"
	"time"

	"synotransfer/internal/nas"
)

func (a *app) worker(ctx context.Context) {
	tick := time.NewTicker(2 * time.Second)
	defer tick.Stop()
	for ctx.Err() == nil {
		if !a.processOne(ctx) {
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
			case <-a.workerWake:
			}
		}
	}
}

func (a *app) processOne(ctx context.Context) bool {
	if !a.updates.begin() {
		return false
	}
	defer a.updates.end()
	f, e := a.claim(ctx)
	if e != nil {
		return false
	}
	wake(a.workerWake)
	run, cancel := context.WithTimeout(ctx, 36*time.Hour)
	defer cancel()
	a.process(run, &f)
	return true
}
func (a *app) claim(ctx context.Context) (File, error) {
	// There is one spool owner. Each worker reserves a single file, never an entire batch.
	return scanFile(a.db.QueryRowContext(ctx, `UPDATE files SET state='delivering',changed=now(),lease_until=now()+interval '37 hours'
 WHERE id=(SELECT id FROM files WHERE state IN ('verifying','uncertain') AND NOT purged AND retry_at<=now() ORDER BY retry_at,created FOR UPDATE SKIP LOCKED LIMIT 1)
 RETURNING `+fileColumns))
}

var badContent = errors.New("checksum")

func (a *app) verify(ctx context.Context, f *File) error {
	if f.Size == 0 {
		o, e := a.spool.OpenFile(f.ID, os.O_CREATE|os.O_WRONLY, 0600)
		if e != nil {
			return e
		}
		if e = o.Sync(); e != nil {
			o.Close()
			return e
		}
		o.Close()
		if e = syncDir(a.spool); e != nil {
			return e
		}
	}
	src, e := a.spool.Open(f.ID)
	if e != nil {
		return e
	}
	defer src.Close()
	info, e := src.Stat()
	if e != nil || info.Size() != f.Size || !info.Mode().IsRegular() {
		return badContent
	}
	rows, e := a.db.QueryContext(ctx, "SELECT pos,n,digest FROM chunks WHERE file=$1 ORDER BY pos", f.ID)
	if e != nil {
		return e
	}
	defer rows.Close()
	h := sha256.New()
	proof := sha256.New()
	buf := make([]byte, min(chunkSize, f.Size))
	var pos int64
	for rows.Next() {
		var start, n int64
		var digest string
		if e = rows.Scan(&start, &n, &digest); e != nil {
			return e
		}
		if start != pos || n <= 0 || n != min(f.Size-pos, chunkSize) {
			return badContent
		}
		if _, e = io.ReadFull(src, buf[:n]); e != nil {
			return e
		}
		sum := sha256.Sum256(buf[:n])
		if hex.EncodeToString(sum[:]) != digest {
			return badContent
		}
		h.Write(buf[:n])
		proof.Write(sum[:])
		pos += n
	}
	if e = rows.Err(); e != nil {
		return e
	}
	if pos != f.Size || f.Size > 0 && strings.HasPrefix(f.Fingerprint, "blocks:") && !equal(f.Proof, hex.EncodeToString(proof.Sum(nil))) {
		return badContent
	}
	hash := hex.EncodeToString(h.Sum(nil))
	if f.Digest != "" && !equal(f.Digest, hash) {
		return badContent
	}
	f.Digest = hash
	_, e = a.db.ExecContext(ctx, "UPDATE files SET digest=$1 WHERE id=$2 AND state='delivering'", hash, f.ID)
	return e
}
func (a *app) process(ctx context.Context, f *File) {
	l, e := getLink(ctx, a.db, f.Link, false)
	if e != nil {
		a.finish(f, "retry", "offline")
		return
	}
	if f.Attempted {
		// Never send a second copy after a lost response. Verify the exact destination.
		a.reconcile(ctx, l, f)
		return
	}
	s, _, e := a.settings(ctx)
	if e != nil {
		a.finish(f, "retry", "offline")
		return
	}
	scans := a.scans(s, l)
	ask := scans && pendingScan(l, f)
	if ask {
		// Take a turn before reading the file, so a busy queue does no work.
		wait, ok := a.scanner.turn(f.ID)
		if wait > 0 {
			a.postpone(ctx, f, wait)
			return
		}
		if !ok {
			f.markUnscanned()
			ask = false
		}
	}
	if e = a.verify(ctx, f); e != nil {
		if errors.Is(e, badContent) {
			a.finish(f, "error", "checksum")
		} else if errors.Is(e, os.ErrNotExist) {
			a.finish(f, "error", "spool_lost")
		} else {
			a.finish(f, "retry", "offline")
		}
		return
	}
	if ask {
		if wait := a.checkHash(ctx, f); wait > 0 {
			a.postpone(ctx, f, wait)
			return
		}
	}
	if scans && f.Scan == "flagged" {
		if l.Kind == "send" {
			a.finish(f, "error", "malware_send")
		} else {
			a.finish(f, "pending", "malware")
		}
		return
	}
	if l.Kind == "send" {
		if l.State != "draft" {
			a.finish(f, "cancelled", "closed")
			return
		}
		a.finish(f, "ready", "")
		return
	}
	if l.Kind != "request" || (!l.live() && f.Approver == "") {
		a.finish(f, "pending", "closed")
		return
	}
	user := l.Owner
	scope := &l
	if f.Approver != "" {
		m, ok := a.member(f.Approver)
		if !ok || !m.Admin {
			a.finish(f, "pending", "denied")
			return
		}
		user = f.Approver
		scope = nil
	}
	access, _, e := a.checkDelivery(ctx, user, l.Opt.Destination, l.Opt.DestinationID, scope)
	if e != nil {
		a.deliveryError(f, e)
		return
	}
	// Bind the unique batch directory and every component below it before the first write.
	dir, e := a.ensureFolder(ctx, access, l, f)
	if e != nil {
		a.deliveryError(f, e)
		return
	}
	name := path.Base(f.Name)
	dest, e := nas.Child(dir, name)
	if e != nil {
		a.finish(f, "pending", "bad_name")
		return
	}
	f.Destination = dest
	access, _, e = a.checkDelivery(ctx, user, l.Opt.Destination, l.Opt.DestinationID, scope)
	if e != nil {
		a.deliveryError(f, e)
		return
	}
	if e = a.checkCreation(ctx, access, dir, name); e != nil {
		a.deliveryError(f, e)
		return
	}
	g := access.service
	if e = a.checkFolderChain(ctx, g, l, f); e != nil {
		a.deliveryError(f, e)
		return
	}
	src, e := a.spool.Open(f.ID)
	if e != nil {
		a.finish(f, "error", "spool_lost")
		return
	}
	defer src.Close()
	// Store the intent durably before any network call that could write data.
	e = transact(ctx, a.db, func(tx *sql.Tx) error {
		latest, e := getLink(ctx, tx, l.ID, true)
		if e != nil {
			return e
		}
		if (!latest.live() && f.Approver == "") || latest.Opt.Destination != l.Opt.Destination || latest.Opt.DestinationID != l.Opt.DestinationID {
			return gone
		}
		r, e := tx.ExecContext(ctx, "UPDATE files SET destination=$1,attempted=true,changed=now() WHERE id=$2 AND state='delivering' AND NOT attempted", dest, f.ID)
		if e != nil {
			return e
		}
		if n, _ := r.RowsAffected(); n != 1 {
			return nas.Conflict
		}
		return event(ctx, tx, user, "delivery_started", l.ID, f.ID, f.Size, "")
	})
	if e != nil {
		a.deliveryError(f, e)
		return
	}
	f.Attempted = true
	if e = a.store.Put(ctx, g, dir, name, src, f.Size); e != nil {
		if errors.Is(e, nas.Conflict) || errors.Is(e, nas.Denied) || errors.Is(e, nas.Invalid) {
			// A definite refusal from File Station is different from a transport failure.
			f.Attempted = false
			a.finish(f, "pending", asProblem(e).code)
			return
		}
	}
	a.reconcile(ctx, l, f)
}
func (a *app) deliveryError(f *File, e error) {
	code := asProblem(e).code
	if code == "offline" || code == "internal" || code == "busy" {
		a.finish(f, "retry", "offline")
	} else {
		a.finish(f, "pending", code)
	}
}
func (a *app) ensureFolder(ctx context.Context, access deliveryAccess, l Link, f *File) (string, error) {
	g := access.service
	// Serialize only directory allocation, not byte streams.
	a.folderMu.Lock()
	defer a.folderMu.Unlock()
	parent := l.Opt.Destination
	dirs := []string{"ST-" + f.Batch}
	if dir := path.Dir(f.Name); dir != "." {
		dirs = append(dirs, strings.Split(dir, "/")...)
	}
	for _, part := range dirs {
		full, e := nas.Child(parent, part)
		if e != nil {
			return "", e
		}
		var identity string
		e = a.db.QueryRowContext(ctx, "SELECT identity FROM delivery_folders WHERE batch=$1 AND path=$2", f.Batch, full).Scan(&identity)
		if errors.Is(e, sql.ErrNoRows) {
			if e = a.checkCreation(ctx, access, parent, part); e != nil {
				return "", e
			}
			created, e := a.store.Mkdir(ctx, g, parent, part)
			if e != nil {
				return "", e
			}
			if !created.Dir || created.Path != full || created.Identity == "" {
				return "", nas.Changed
			}
			identity = created.Identity
			if _, e = a.db.ExecContext(ctx, "INSERT INTO delivery_folders(batch,path,identity) VALUES($1,$2,$3)", f.Batch, full, identity); e != nil {
				return "", e
			}
		} else if e != nil {
			return "", e
		}
		node, e := a.store.Stat(ctx, g, full)
		if e != nil {
			return "", e
		}
		if node.Identity != identity || !node.Dir || !node.Write {
			return "", nas.Changed
		}
		parent = full
	}
	return parent, nil
}
func (a *app) checkFolderChain(ctx context.Context, g nas.Grant, l Link, f *File) error {
	base := l.Opt.Destination
	if f.Destination != base+"/ST-"+f.Batch+"/"+f.Name || !nas.Valid(f.Destination) {
		return nas.Changed
	}
	for dir := path.Dir(f.Destination); dir != base; dir = path.Dir(dir) {
		if !nas.Inside(dir, base) {
			return nas.Changed
		}
		var identity string
		if err := a.db.QueryRowContext(ctx, "SELECT identity FROM delivery_folders WHERE batch=$1 AND path=$2", f.Batch, dir).Scan(&identity); err != nil {
			return err
		}
		n, e := a.store.Stat(ctx, g, dir)
		if e != nil {
			return e
		}
		if n.Path != dir || !n.Dir || !n.Read || identity == "" || n.Identity != identity {
			return nas.Changed
		}
	}
	return nil
}
func (a *app) reconcile(ctx context.Context, l Link, f *File) {
	if f.Destination == "" || !nas.Inside(f.Destination, l.Opt.Destination+"/ST-"+f.Batch) || f.Digest == "" {
		a.finish(f, "uncertain", "verification")
		return
	}
	s, e := a.storageSettings(ctx, l.Opt.Destination)
	if e != nil || !nas.Allowed(l.Opt.Destination, s.Receive) {
		a.finish(f, "uncertain", "verification")
		return
	}
	g, base, e := a.checkService(ctx, l.Opt.Destination)
	if e != nil || base.Identity != l.Opt.DestinationID {
		a.finish(f, "uncertain", "verification")
		return
	}
	// Refuse a lookalike path if a directory was moved while DSM was busy.
	if e = a.checkFolderChain(ctx, g, l, f); e != nil {
		a.finish(f, "uncertain", "verification")
		return
	}
	n, e := a.store.Stat(ctx, g, f.Destination)
	if e != nil || n.Dir || !n.Read || n.Path != f.Destination || n.Size != f.Size {
		a.finish(f, "uncertain", "verification")
		return
	}
	remote, e := a.store.Open(ctx, g, f.Destination, 0, f.Size, f.Size)
	if e != nil {
		a.finish(f, "uncertain", "verification")
		return
	}
	h := sha256.New()
	size, e := io.Copy(h, io.LimitReader(remote, f.Size+1))
	remote.Close()
	if e != nil || size != f.Size || !equal(hex.EncodeToString(h.Sum(nil)), f.Digest) {
		a.finish(f, "uncertain", "verification")
		return
	}
	end, e := a.store.Stat(ctx, g, f.Destination)
	if e != nil || end.Revision != n.Revision || end.Identity != n.Identity || end.Path != f.Destination {
		a.finish(f, "uncertain", "verification")
		return
	}
	f.SavedIdentity, f.SavedRevision = end.Identity, end.Revision
	a.finish(f, "saved", "")
}
func (a *app) finish(f *File, state, reason string) {
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	retry := now()
	receipt := ""
	switch state {
	case "saved", "ready":
		receipt = id()
	case "retry":
		f.Retries++
		state = "verifying"
		retry = retry.Add(time.Second * time.Duration(1<<min(7, f.Retries)))
		if f.Retries > 4 {
			state = "error"
		}
	case "uncertain":
		f.Retries++
		retry = retry.Add(time.Second * time.Duration(1<<min(9, f.Retries)))
		if f.Retries > 6 {
			retry = retry.Add(24 * time.Hour)
		}
	}
	err := transact(ctx, a.db, func(tx *sql.Tx) error {
		r, e := tx.ExecContext(ctx, `UPDATE files SET state=$1,reason=$2,changed=now(),retry_at=$3,retries=$4,receipt=$5,attempted=$6,
   lease_until=NULL,notified=CASE WHEN $1='saved' THEN false ELSE notified END,saved_identity=$8,saved_revision=$9,scan=$10,scan_hits=$11,
   pending_since=CASE WHEN $1 IN ('pending','uncertain') THEN COALESCE(pending_since,now()) ELSE NULL END
   WHERE id=$7 AND state='delivering'`, state, reason, retry, f.Retries, receipt, f.Attempted, f.ID, f.SavedIdentity, f.SavedRevision, f.Scan, f.ScanHits)
		if e != nil {
			return e
		}
		if n, _ := r.RowsAffected(); n != 1 {
			return nas.Conflict
		}
		return event(ctx, tx, f.Approver, state, f.Link, f.ID, f.Size, reason)
	})
	if err == nil {
		f.State = state
		f.Receipt = receipt
		if state == "saved" {
			a.purge(ctx, f.ID)
		}
		if state == "saved" || state == "pending" || state == "uncertain" {
			a.fileNotice(ctx, *f)
		}
		if state != "verifying" && state != "ready" {
			a.batchNotice(ctx, f.Batch)
		}
	}
}
func (a *app) purge(ctx context.Context, key string) error {
	if !idPattern.MatchString(key) {
		return nas.Invalid
	}
	return transact(ctx, a.db, func(tx *sql.Tx) error {
		f, e := scanFile(tx.QueryRowContext(ctx, "SELECT "+fileColumns+" FROM files WHERE id=$1 FOR UPDATE", key))
		if e != nil || f.Purged {
			return e
		}
		if f.State != "saved" && f.State != "expired" && f.State != "cancelled" {
			return forbidden
		}
		if f.Attempted && f.State != "saved" {
			return forbidden
		}
		if e = a.spool.Remove(key); e != nil && !errors.Is(e, os.ErrNotExist) {
			return e
		}
		// Retain only the block checksums of delivered files, never the bytes.
		// They verify ranges read from the NAS without a second full download.
		if f.State != "saved" || f.SavedIdentity == "" || f.SavedRevision == "" {
			if _, e = tx.ExecContext(ctx, "DELETE FROM chunks WHERE file=$1", key); e != nil {
				return e
			}
		}
		_, e = tx.ExecContext(ctx, "UPDATE files SET purged=true WHERE id=$1", key)
		return e
	})
}
