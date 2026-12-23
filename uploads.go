package main

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"os"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"golang.org/x/text/cases"
	"synotransfer/internal/nas"
)

type File struct {
	ID            string     `json:"id"`
	Link          string     `json:"link"`
	Batch         string     `json:"batch"`
	Who           string     `json:"-"`
	Name          string     `json:"name"`
	Size          int64      `json:"size"`
	Fingerprint   string     `json:"fingerprint"`
	Proof         string     `json:"proof,omitempty"`
	Reserved      bool       `json:"-"`
	Position      int64      `json:"position"`
	State         string     `json:"state"`
	Digest        string     `json:"digest"`
	Receipt       string     `json:"receipt"`
	Reason        string     `json:"reason"`
	Created       time.Time  `json:"created"`
	Changed       time.Time  `json:"changed"`
	Retries       int        `json:"retries"`
	Destination   string     `json:"-"`
	Attempted     bool       `json:"-"`
	Pending       *time.Time `json:"pendingSince"`
	Approver      string     `json:"-"`
	Purged        bool       `json:"-"`
	SavedIdentity string     `json:"-"`
	SavedRevision string     `json:"-"`
}

const fileColumns = `id,link,batch,who,name,size,fingerprint,position,state,digest,receipt,reason,created,changed,retries,destination,attempted,pending_since,approver,purged,proof,reserved,saved_identity,saved_revision`

func scanFile(row scanner) (f File, e error) {
	e = row.Scan(&f.ID, &f.Link, &f.Batch, &f.Who, &f.Name, &f.Size, &f.Fingerprint, &f.Position, &f.State, &f.Digest, &f.Receipt, &f.Reason,
		&f.Created, &f.Changed, &f.Retries, &f.Destination, &f.Attempted, &f.Pending, &f.Approver, &f.Purged, &f.Proof, &f.Reserved, &f.SavedIdentity, &f.SavedRevision)
	return
}
func collectFiles(ctx context.Context, db dbOps, filter string, args ...any) ([]File, error) {
	rows, err := db.QueryContext(ctx, "SELECT "+fileColumns+" FROM files WHERE "+filter+" ORDER BY created,name", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []File{}
	for rows.Next() {
		f, e := scanFile(rows)
		if e != nil {
			return nil, e
		}
		list = append(list, f)
	}
	return list, rows.Err()
}
func (x *request) actor() string {
	if x.public {
		return x.visitor
	}
	return x.user
}
func (x *request) canUpload(l Link) bool {
	if x.public {
		return l.Kind == "request" && l.live() && l.Revision == x.link.Revision
	}
	return x.user == l.Owner && l.Kind == "send" && l.State == "draft" && (l.Expires == nil || now().Before(*l.Expires))
}
func (x *request) loadUpload(db dbOps, lock bool) (File, error) {
	fid := x.r.PathValue("file")
	if !idPattern.MatchString(fid) {
		return File{}, notFound
	}
	l, e := getLink(x, db, x.id(), false)
	if e != nil || !x.canUpload(l) {
		return File{}, gone
	}
	q := "SELECT " + fileColumns + " FROM files WHERE link=$1 AND id=$2 AND who=$3"
	if lock {
		q += " FOR UPDATE"
	}
	return scanFile(db.QueryRowContext(x, q, x.id(), fid, x.actor()))
}

type fileInput struct {
	Name        string `json:"name"`
	Size        int64  `json:"size"`
	Fingerprint string `json:"fingerprint"`
}
type FormFields struct {
	Name    string   `json:"name"`
	Email   string   `json:"email"`
	Comment string   `json:"comment"`
	Answers []string `json:"answers"`
}
type batchInput struct {
	Key    string      `json:"key"`
	Fields FormFields  `json:"fields"`
	Files  []fileInput `json:"files"`
}

var digestPattern = regexp.MustCompile(`^[0-9a-f]{64}$`)

func (b *batchInput) check(l Link, s Settings) (int64, error) {
	o := l.Opt
	if !idPattern.MatchString(b.Key) || len(b.Files) == 0 || len(b.Files) > min(s.MaxFiles, o.MaxFiles) {
		return 0, fail(400, "count")
	}
	if l.Kind == "send" && len(b.Files) != o.Expected {
		return 0, fail(409, "incomplete")
	}
	f := b.Fields
	if !single(f.Name, 140) || !clean(f.Comment, 2000) || f.Email != "" && !validEmail(f.Email) || len(f.Answers) != len(o.Fields) {
		return 0, fail(400, "fields")
	}
	if o.Receipt && f.Email == "" {
		return 0, fail(400, "fields")
	}
	for i, v := range f.Answers {
		if !clean(v, 500) || o.Fields[i].Required && v == "" {
			return 0, fail(400, "fields")
		}
	}
	var n int64
	seen := map[string]bool{}
	for _, it := range b.Files {
		if l.Kind == "request" && !nas.Valid(l.Opt.Destination+"/ST-"+b.Key+"/"+it.Name) {
			return 0, nas.Invalid
		}
		if !nas.Relative(it.Name) || !digestPattern.MatchString(strings.TrimPrefix(it.Fingerprint, "blocks:")) {
			return 0, nas.Invalid
		}
		if it.Size < 0 || it.Size > min(o.MaxFile, s.MaxFile) {
			return 0, fail(413, "file_limit")
		}
		n += it.Size
		if n > min(s.MaxBatch, o.MaxBatch) {
			return 0, fail(413, "batch_limit")
		}
		if len(o.Extensions) > 0 && !slices.Contains(o.Extensions, strings.TrimPrefix(strings.ToLower(path.Ext(it.Name)), ".")) {
			return 0, fail(400, "extension")
		}
		name := cases.Fold().String(it.Name)
		if seen[name] {
			return 0, fail(409, "duplicate")
		}
		seen[name] = true
	}
	for name := range seen {
		for parent := path.Dir(name); parent != "."; parent = path.Dir(parent) {
			if seen[parent] {
				return 0, fail(409, "duplicate")
			}
		}
	}
	return n, nil
}
func diskFree(dir string) int64 {
	free, _ := availableBytes(dir)
	return free
}
func availableBytes(dir string) (int64, error) {
	var s syscall.Statfs_t
	if e := syscall.Statfs(dir, &s); e != nil {
		return 0, e
	}
	return int64(s.Bavail) * int64(s.Bsize), nil
}

var noSpace = problem{507, "space"}

// Only a measured shortage can justify cancelling someone else's upload.
// Quotas, filesystem errors and failed writes also return 507 to the client.
type reservationPressure int64

func (reservationPressure) Error() string { return noSpace.Error() }
func (reservationPressure) Unwrap() error { return noSpace }

func (a *app) shortfall(ctx context.Context, tx *sql.Tx, n int64) (int64, error) {
	if _, e := tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock(6191215)"); e != nil {
		return 0, e
	}
	var size, remaining int64
	if err := tx.QueryRowContext(ctx, "SELECT COALESCE(sum(size),0),COALESCE(sum(size-position),0) FROM files WHERE reserved AND NOT purged").Scan(&size, &remaining); err != nil {
		return 0, err
	}
	free, err := availableBytes(a.cfg.Staging)
	if err != nil || n > a.cfg.Capacity {
		return 0, noSpace
	}
	return max(size+n-a.cfg.Capacity, remaining+n+a.cfg.MinFree-free), nil
}

func (a *app) reserve(ctx context.Context, tx *sql.Tx, n int64) error {
	missing, err := a.shortfall(ctx, tx, n)
	if err != nil {
		return err
	}
	if missing > 0 {
		return reservationPressure(n)
	}
	return nil
}

// A visitor can always upload one file of any admitted size. Beyond that,
// unfinished files may only hold part of the staging space, per visitor and
// per link, so one contribution cannot stop all the others.
func (x *request) checkShare(tx *sql.Tx, f File) error {
	var own, link int64
	if err := tx.QueryRowContext(x, `SELECT COALESCE(sum(size) FILTER(WHERE who=$2),0),COALESCE(sum(size),0)
 FROM files WHERE link=$1 AND state='uploading' AND reserved AND NOT purged`, f.Link, f.Who).Scan(&own, &link); err != nil {
		return err
	}
	if own > 0 && own+f.Size > x.cfg.Capacity/4 || link > 0 && link+f.Size > x.cfg.Capacity/2 {
		return noSpace
	}
	return nil
}

// Recheck under the reservation lock. Take only the oldest idle public
// uploads needed to fit the request, or none if even all of them would not fit.
func (a *app) reclaim(ctx context.Context, n int64) bool {
	files := map[string]string{}
	err := transact(ctx, a.db, func(tx *sql.Tx) error {
		missing, e := a.shortfall(ctx, tx, n)
		if e != nil || missing <= 0 {
			return e
		}
		rows, e := tx.QueryContext(ctx, `WITH idle AS (
 SELECT id,size,changed FROM files WHERE state='uploading' AND reserved AND position>0 AND position<size
   AND NOT purged AND NOT attempted AND changed<now()-interval '1 hour'
   AND link IN (SELECT id FROM links WHERE kind='request') FOR UPDATE SKIP LOCKED
 ), ranked AS (
 SELECT id,sum(size) OVER (ORDER BY changed,id)-size AS earlier,sum(size) OVER () AS total FROM idle
 )
 UPDATE files SET state='cancelled',reason='idle',changed=now()
 WHERE id IN (SELECT id FROM ranked WHERE earlier<$1 AND total>=$1) RETURNING id,batch`, missing)
		if e != nil {
			return e
		}
		defer rows.Close()
		for rows.Next() {
			var key, batch string
			if e = rows.Scan(&key, &batch); e != nil {
				return e
			}
			files[key] = batch
		}
		if e = rows.Err(); e != nil {
			return e
		}
		if len(files) == 0 {
			return noSpace
		}
		return nil
	})
	if err != nil {
		return false
	}
	freed := len(files) == 0
	for key, batch := range files {
		freed = a.purge(ctx, key) == nil || freed
		a.batchNotice(ctx, batch)
	}
	return freed
}

// Try once more only when the volume was full and something could be freed.
func (x *request) reserving(work func(*sql.Tx) error) error {
	err := transact(x, x.db, work)
	if n, ok := err.(reservationPressure); ok && x.reclaim(x, int64(n)) {
		err = transact(x, x.db, work)
	}
	return err
}

// Hold the row lock before reserving. Concurrent clients resuming the same
// file must share a single reservation until it is released by purge.
func (x *request) reserveUpload(tx *sql.Tx, f File) error {
	if f.Reserved {
		return nil
	}
	if !x.public || f.Position != 0 || f.State != "uploading" || f.Purged {
		return fail(409, "locked")
	}
	if err := x.reserve(x, tx, f.Size); err != nil {
		return err
	}
	if err := x.checkShare(tx, f); err != nil {
		return err
	}
	_, err := tx.ExecContext(x, "UPDATE files SET reserved=true,reserved_at=now(),changed=now() WHERE id=$1", f.ID)
	return err
}

func createBatch(x *request) (any, error) {
	var in batchInput
	release, e := x.bodies.acquire(x)
	if e != nil {
		return nil, e
	}
	defer release()
	if x.read(&in) != nil {
		return nil, invalid
	}
	actor := x.actor()
	batch := id()
	var closed bool
	s, _, e := x.settings(x)
	if e != nil {
		return nil, e
	}
	err := x.reserving(func(tx *sql.Tx) error {
		l, e := getLink(x, tx, x.id(), true)
		if e != nil {
			return e
		}
		if !x.canUpload(l) {
			return gone
		}
		if x.public && x.email != "" {
			in.Fields.Email = x.email
		}
		n, e := in.check(l, s)
		if e != nil {
			return e
		}
		closed = l.requestsClosed()
		digest := signed(x.vault.signing, "batch_request:"+toJSON(in))
		var prior, original string
		err := tx.QueryRowContext(x, "SELECT id,request_digest FROM batches WHERE who=$1 AND link=$2 AND idempotency=$3", actor, l.ID, in.Key).Scan(&prior, &original)
		if err == nil {
			if !equal(digest, original) {
				return fail(409, "request_changed")
			}
			batch = prior
			return nil
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if l.Kind == "send" {
			var exists bool
			if e = tx.QueryRowContext(x, "SELECT EXISTS(SELECT 1 FROM batches WHERE link=$1)", l.ID).Scan(&exists); e != nil {
				return e
			}
			if exists {
				return fail(409, "duplicate")
			}
		} else {
			if closed {
				return fail(410, "uses")
			}
			if !x.consume(x, tx, "batch:"+x.visitor, 40, time.Hour) || !x.consume(x, tx, "batch-link-ip:"+l.ID+":"+network(x.ip()), 200, time.Hour) {
				return fail(429, "busy")
			}
			// Bound the unfinished work, not only the rate at which it arrives.
			var own, open int
			if e = tx.QueryRowContext(x, `SELECT count(*) FILTER(WHERE who=$2),count(*) FROM files
 WHERE link=$1 AND state IN ('uploading','verifying','delivering')`, l.ID, actor).Scan(&own, &open); e != nil {
				return e
			}
			if limit := min(s.MaxFiles, l.Opt.MaxFiles); own+len(in.Files) > 2*limit || open+len(in.Files) > 10*limit {
				return fail(429, "unfinished")
			}
			l.Uses++
			closed = l.requestsClosed()
			if _, e = tx.ExecContext(x, "UPDATE links SET uses=uses+1 WHERE id=$1", l.ID); e != nil {
				return e
			}
		}
		// Copies for a send must coexist until expiration. Incoming material is
		// persisted progressively, so unstarted files consume no disk reservation.
		if l.Kind == "send" {
			if e = x.reserve(x, tx, n); e != nil {
				return e
			}
		}
		if _, e = tx.ExecContext(x, `INSERT INTO batches(id,link,who,fields,idempotency,request_digest,summary_due) VALUES($1,$2,$3,$4,$5,$6,$7)`, batch, l.ID, actor, toJSON(in.Fields), in.Key, digest, l.Kind == "request" && l.Opt.Notify); e != nil {
			return e
		}
		stmt, e := tx.PrepareContext(x, `INSERT INTO files(id,link,batch,who,name,size,fingerprint,state,reserved) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)`)
		if e != nil {
			return e
		}
		defer stmt.Close()
		for _, v := range in.Files {
			state := "uploading"
			if v.Size == 0 {
				state = "verifying"
			}
			if _, e = stmt.ExecContext(x, id(), l.ID, batch, actor, v.Name, v.Size, v.Fingerprint, state, l.Kind == "send" || v.Size == 0); e != nil {
				return e
			}
		}
		return event(x, tx, x.user, "batch", l.ID, batch, n, "")
	})
	if err != nil {
		return nil, err
	}
	wake(x.workerWake)
	list, e := collectFiles(x, x.db, "batch=$1 AND who=$2", batch, actor)
	return obj{"id": batch, "files": list, "chunkSize": chunkSize, "closed": closed}, e
}
func filesList(x *request) (any, error) {
	if x.public {
		if x.link.Kind != "request" {
			return nil, forbidden
		}
		rows, e := collectFiles(x, x.db, "link=$1 AND who=$2", x.id(), x.visitor)
		return obj{"files": rows, "active": x.link.live(), "closed": x.link.requestsClosed()}, e
	}
	l, e := getLink(x, x.db, x.id(), false)
	if e != nil || !x.canInspect(l) {
		return nil, notFound
	}
	rows, e := collectFiles(x, x.db, "link=$1", l.ID)
	return obj{"files": rows, "active": l.live()}, e
}
func setOffset(w http.ResponseWriter, f File) {
	w.Header().Set("Tus-Resumable", "1.0.0")
	w.Header().Set("Upload-Offset", decimal(f.Position))
	w.Header().Set("Upload-Length", decimal(f.Size))
	w.Header().Set("Upload-State", f.State)
}
func headUpload(x *request) (any, error) {
	f, e := x.loadUpload(x.db, false)
	if e != nil {
		return nil, e
	}
	setOffset(x.w, f)
	x.w.WriteHeader(200)
	return nil, nil
}
func chunkPrefix(x *request) (any, error) {
	f, e := x.loadUpload(x.db, false)
	if e != nil {
		return nil, e
	}
	start, err := strconv.ParseInt(x.r.URL.Query().Get("from"), 10, 64)
	if err != nil || start < 0 || start > f.Position || start%chunkSize != 0 {
		return nil, invalid
	}
	rows, e := x.db.QueryContext(x, "SELECT digest FROM chunks WHERE file=$1 AND pos>=$2 ORDER BY pos LIMIT 512", f.ID, start)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	hashes := []string{}
	for rows.Next() {
		var s string
		if e = rows.Scan(&s); e != nil {
			return nil, e
		}
		hashes = append(hashes, s)
	}
	return obj{"hashes": hashes, "position": f.Position}, rows.Err()
}

// Bind an upload to its entire contents, not just its name, size or start.
// This is idempotent when a connection drops after the server commits.
func bindUpload(x *request) (any, error) {
	var in struct{ Proof string }
	if x.readSmall(&in) != nil || !digestPattern.MatchString(in.Proof) {
		return nil, invalid
	}
	err := x.reserving(func(tx *sql.Tx) error {
		f, e := x.loadUpload(tx, true)
		if e != nil {
			return e
		}
		if f.State != "uploading" || f.Purged || !strings.HasPrefix(f.Fingerprint, "blocks:") {
			return fail(409, "locked")
		}
		if f.Proof != "" {
			if !equal(f.Proof, in.Proof) {
				return fail(409, "wrong_file")
			}
			return x.reserveUpload(tx, f)
		}
		if f.Position != 0 {
			return fail(409, "offset")
		}
		if e = x.reserveUpload(tx, f); e != nil {
			return e
		}
		_, e = tx.ExecContext(x, "UPDATE files SET proof=$1,changed=now() WHERE id=$2", in.Proof, f.ID)
		return e
	})
	return obj{"ok": true}, err
}

func patchUpload(x *request) (any, error) {
	x.w.Header().Set("Tus-Resumable", "1.0.0")
	if x.r.Header.Get("Tus-Resumable") != "1.0.0" {
		return nil, fail(412, "protocol")
	}
	if x.r.Header.Get("Content-Type") != "application/offset+octet-stream" {
		return nil, fail(415, "protocol")
	}
	offset, e := strconv.ParseInt(x.r.Header.Get("Upload-Offset"), 10, 64)
	if e != nil || offset < 0 {
		return nil, invalid
	}
	release, e := x.slot(x)
	if e != nil {
		return nil, e
	}
	defer release()
	f, e := x.loadUpload(x.db, false)
	if e != nil {
		return nil, e
	}
	if strings.HasPrefix(f.Fingerprint, "blocks:") && f.Proof == "" {
		return nil, fail(409, "proof_required")
	}
	if f.State != "uploading" || offset != f.Position {
		// Drain a bounded, authenticated retry before replying. Closing a TCP
		// connection with unread bytes can hide the 409 and the correct offset.
		if x.r.ContentLength > 0 && x.r.ContentLength <= chunkSize {
			_, _ = io.CopyN(io.Discard, x.r.Body, x.r.ContentLength)
		}
		setOffset(x.w, f)
		return nil, fail(409, "offset")
	}
	n := min(chunkSize, f.Size-offset)
	if n <= 0 || x.r.ContentLength != n {
		return nil, fail(400, "length")
	}
	if diskFree(x.cfg.Staging) < n+x.cfg.MinFree {
		return nil, fail(507, "space")
	}
	data := make([]byte, n)
	if _, e = io.ReadFull(x.r.Body, data); e != nil {
		return nil, fail(400, "length")
	}
	digest := sha256.Sum256(data)
	if !equal(x.r.Header.Get("Upload-Checksum"), "sha256 "+base64.StdEncoding.EncodeToString(digest[:])) {
		return nil, fail(460, "checksum")
	}
	e = x.reserving(func(tx *sql.Tx) error {
		latest, e := x.loadUpload(tx, true)
		if e != nil {
			return e
		}
		if latest.State != "uploading" || latest.Position != offset || latest.Purged {
			setOffset(x.w, latest)
			return fail(409, "offset")
		}
		if e = x.reserveUpload(tx, latest); e != nil {
			return e
		}
		if diskFree(x.cfg.Staging) < n+x.cfg.MinFree {
			return fail(507, "space")
		}
		dst, e := x.spool.OpenFile(f.ID, os.O_CREATE|os.O_WRONLY, 0600)
		if e != nil {
			return fail(507, "space")
		}
		defer dst.Close()
		info, e := dst.Stat()
		if e != nil || info.Size() < offset {
			return fail(409, "spool_lost")
		}
		if info.Size() != offset {
			if err := dst.Truncate(offset); err != nil {
				return err
			}
		}
		if _, err := dst.WriteAt(data, offset); err != nil {
			return fail(507, "space")
		}
		if dst.Sync() != nil {
			return fail(507, "space")
		}
		if offset == 0 {
			if err := syncDir(x.spool); err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(x, "INSERT INTO chunks(file,pos,n,digest) VALUES($1,$2,$3,$4)", f.ID, offset, n, hex.EncodeToString(digest[:])); err != nil {
			return err
		}
		f.Position += n
		if f.Position == f.Size {
			f.State = "verifying"
		}
		_, err := tx.ExecContext(x, "UPDATE files SET position=$1,state=$2,changed=now(),retry_at=now() WHERE id=$3", f.Position, f.State, f.ID)
		return err
	})
	if e != nil {
		return nil, e
	}
	if f.State == "verifying" {
		wake(x.workerWake)
	}
	setOffset(x.w, f)
	x.w.WriteHeader(204)
	return nil, nil
}
func syncDir(root *os.Root) error {
	f, e := root.Open(".")
	if e != nil {
		return e
	}
	defer f.Close()
	return f.Sync()
}
func uploadAction(x *request) (any, error) {
	var input struct{ Action string }
	if x.readSmall(&input) != nil {
		return nil, invalid
	}
	var fid, batch string
	err := transact(x, x.db, func(tx *sql.Tx) error {
		f, e := x.loadUpload(tx, true)
		if e != nil {
			return e
		}
		fid = f.ID
		batch = f.Batch
		if f.Purged || f.Attempted || !slices.Contains([]string{"uploading", "error"}, f.State) {
			return fail(409, "locked")
		}
		switch input.Action {
		case "cancel":
			if _, e = tx.ExecContext(x, "UPDATE files SET state='cancelled',changed=now() WHERE id=$1", fid); e != nil {
				return e
			}
		case "retry":
			if f.State != "error" {
				return fail(409, "locked")
			}
			if f.Reason == "checksum" || f.Reason == "spool_lost" {
				if _, e = tx.ExecContext(x, "DELETE FROM chunks WHERE file=$1", fid); e != nil {
					return e
				}
				f.Position = 0
			}
			if _, e = tx.ExecContext(x, `UPDATE files SET position=$1,state=CASE WHEN size=$1 THEN 'verifying' ELSE 'uploading' END,retries=0,reason='',changed=now(),retry_at=now() WHERE id=$2`, f.Position, fid); e != nil {
				return e
			}
		default:
			return invalid
		}
		return event(x, tx, x.user, input.Action, f.Link, fid, 0, "")
	})
	if err != nil {
		return nil, err
	}
	wake(x.workerWake)
	if input.Action == "cancel" && x.public {
		x.batchNotice(x, batch)
	}
	return obj{"ok": true}, nil
}
