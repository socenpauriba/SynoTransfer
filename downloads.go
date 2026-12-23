package main

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"fmt"
	"io"
	"mime"
	"net/http"
	"path"
	"regexp"
	"strconv"
	"strings"
	"time"

	"synotransfer/internal/nas"
)

type interval struct {
	start, length int64
	partial       bool
}

func byteRange(h string, n int64) (interval, error) {
	all := interval{0, n, false}
	if h == "" {
		return all, nil
	}
	bad := fail(416, "range")
	if n == 0 || !strings.HasPrefix(h, "bytes=") || strings.ContainsAny(h, ",+ \t") {
		return interval{}, bad
	}
	a, b, ok := strings.Cut(strings.TrimPrefix(h, "bytes="), "-")
	if !ok {
		return interval{}, bad
	}
	if a == "" {
		suffix, e := strconv.ParseInt(b, 10, 64)
		if e != nil || suffix <= 0 {
			return interval{}, bad
		}
		length := min(n, suffix)
		return interval{n - length, length, true}, nil
	}
	start, e := strconv.ParseInt(a, 10, 64)
	if e != nil || start < 0 || start >= n {
		return interval{}, bad
	}
	end := n - 1
	if b != "" {
		v, e := strconv.ParseInt(b, 10, 64)
		if e != nil || v < start {
			return interval{}, bad
		}
		end = min(end, v)
	}
	return interval{start, end - start + 1, true}, nil
}
func (x *request) claimDownload(item string) error {
	return transact(x, x.db, func(tx *sql.Tx) error {
		l, e := getLink(x, tx, x.id(), true)
		if e != nil || !l.live() || l.Revision != x.link.Revision {
			return gone
		}
		var claimed bool
		if e = tx.QueryRowContext(x, "SELECT claimed FROM visitors WHERE id=$1 AND link=$2 AND expires>now() FOR UPDATE", x.visitor, l.ID).Scan(&claimed); e != nil {
			return unauthorized
		}
		if !claimed {
			if l.Opt.MaxUses > 0 && l.Uses >= l.Opt.MaxUses {
				return fail(410, "uses")
			}
			if _, e = tx.ExecContext(x, "UPDATE visitors SET claimed=true WHERE id=$1", x.visitor); e != nil {
				return e
			}
			if _, e = tx.ExecContext(x, "UPDATE links SET uses=uses+1 WHERE id=$1", l.ID); e != nil {
				return e
			}
		}
		return event(x, tx, "", "download_started", l.ID, item, 0, "")
	})
}

type counterWriter struct {
	w io.Writer
	n int64
}

func (c *counterWriter) Write(p []byte) (int, error) {
	n, e := c.w.Write(p)
	c.n += int64(n)
	return n, e
}
func (x *request) streamItem(w io.Writer, d downloadEntry, r interval) error {
	if r.length == 0 && d.received == nil {
		return nil
	}
	first := r.start / chunkSize * chunkSize
	last := min(d.Size, (r.start+r.length+chunkSize-1)/chunkSize*chunkSize)
	var stream io.ReadCloser
	var ac sourceAccess
	if d.received != nil {
		g, e := x.checkReceipt(d.received)
		if e != nil || r.length == 0 {
			return e
		}
		stream, e = x.store.Open(x, g, d.received.Destination, first, last-first, d.Size)
		if e != nil {
			return e
		}
	} else if d.original != nil {
		var e error
		ac, e = x.checkOriginal(x, x.link, *d.original)
		if e != nil {
			return e
		}
		stream, e = x.store.Open(x, ac.memberGrant, d.original.Path, first, last-first, d.Size)
		if e != nil {
			return e
		}
	} else {
		src, e := x.spool.Open(d.ID)
		if e != nil {
			return e
		}
		if _, e = src.Seek(first, io.SeekStart); e != nil {
			src.Close()
			return e
		}
		stream = src
	}
	defer stream.Close()
	buf := make([]byte, min(chunkSize, d.Size))
	var checked time.Time
	for pos := first; pos < last; pos += chunkSize {
		if x.Err() != nil {
			return x.Err()
		}
		block := buf[:min(chunkSize, d.Size-pos)]
		if _, e := io.ReadFull(stream, block); e != nil {
			return e
		}
		var expected string
		if d.original != nil {
			ix := pos / chunkSize
			if ix >= int64(len(d.original.Parts)) {
				return nas.Changed
			}
			expected = d.original.Parts[ix]
		} else if e := x.db.QueryRowContext(x, "SELECT digest FROM chunks WHERE file=$1 AND pos=$2", d.ID, pos).Scan(&expected); e != nil {
			return e
		}
		sum := sha256.Sum256(block)
		if hex.EncodeToString(sum[:]) != expected {
			return badContent
		}
		if d.received != nil {
			if _, e := x.checkReceipt(d.received); e != nil {
				return e
			}
		} else if d.original != nil || time.Since(checked) > 2*time.Second {
			if e := x.authorize(false); e != nil {
				return e
			}
			if d.original != nil {
				if e := ac.recheck(x, x.link, *d.original); e != nil {
					return e
				}
			}
			checked = now()
		}
		start := max(int64(0), r.start-pos)
		end := min(int64(len(block)), r.start+r.length-pos)
		if _, e := w.Write(block[start:end]); e != nil {
			return e
		}
	}
	return nil
}
func zipSig(items []downloadEntry) string {
	h := sha256.New()
	for _, d := range items {
		fmt.Fprintf(h, "%s:%s\n", d.ID, d.Stamp)
	}
	return hex.EncodeToString(h.Sum(nil))
}
func (x *request) zipStream(w io.Writer, items []downloadEntry) error {
	archive := zip.NewWriter(w)
	for _, d := range items {
		if !nas.Relative(d.Name) {
			return nas.Invalid
		}
		f, err := archive.CreateHeader(&zip.FileHeader{Name: d.Name, Method: zip.Store, Modified: x.link.Created})
		if err != nil {
			return err
		}
		if err = x.streamItem(f, d, interval{0, d.Size, false}); err != nil {
			return err
		}
	}
	return archive.Close()
}
func safePreview(name string) string {
	switch strings.ToLower(path.Ext(name)) {
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".png":
		return "image/png"
	case ".webp":
		return "image/webp"
	case ".gif":
		return "image/gif"
	}
	return ""
}
func download(x *request) (any, error) {
	if x.link.Kind == "request" {
		return nil, forbidden
	}
	key := x.r.PathValue("file")
	multi := key == "all"
	var item downloadEntry
	var entries []downloadEntry
	var e error
	if multi {
		entries, e = x.downloadEntries()
		if e != nil {
			return nil, e
		}
		if len(entries) == 0 {
			return nil, notFound
		}
		item = downloadEntry{ID: "all", Name: "SynoTransfer.zip", Stamp: zipSig(entries)}
	}
	release, e := x.slot(x)
	if e != nil {
		return nil, e
	}
	defer release()
	if !multi {
		item, e = x.singleDownload(key)
		if e != nil {
			return nil, e
		}
	}
	if x.r.URL.Query().Get("v") != item.Stamp {
		return nil, fail(412, "changed")
	}
	return x.servePayload(item, entries)
}

func (x *request) servePayload(item downloadEntry, entries []downloadEntry) (any, error) {
	key := item.ID
	multi := key == "all"
	private := !x.public && x.link.Kind == "request"
	h := x.w.Header()
	preview := !multi && x.r.URL.Query().Get("preview") == "1"
	disposition, typ := "attachment", "application/octet-stream"
	if multi {
		typ = "application/zip"
	} else if preview {
		typ = safePreview(item.Name)
		if typ == "" || item.Size > 20<<20 {
			return nil, forbidden
		}
		disposition = "inline"
	}
	etag := `"` + item.Stamp + `"`
	if prev := x.r.Header.Get("If-Range"); prev != "" && prev != etag {
		return nil, fail(412, "changed")
	}
	r, e := byteRange(x.r.Header.Get("Range"), item.Size)
	if e != nil {
		h.Set("Content-Range", fmt.Sprintf("bytes */%d", item.Size))
		return nil, e
	}
	if x.r.Method != http.MethodHead && !private {
		if e = x.claimDownload(key); e != nil {
			return nil, e
		}
	}
	// A file opened directly must not become an active page on the portal's origin.
	h.Set("Content-Security-Policy", "sandbox; default-src 'none'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'")
	h.Set("Content-Disposition", mime.FormatMediaType(disposition, map[string]string{"filename": path.Base(item.Name)}))
	h.Set("Content-Type", typ)
	h.Set("ETag", etag)
	if !multi {
		h.Set("Accept-Ranges", "bytes")
		h.Set("Content-Length", decimal(r.length))
		if r.partial {
			h.Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", r.start, r.start+r.length-1, item.Size))
		}
	}
	status := 200
	if r.partial {
		status = 206
	}
	x.w.WriteHeader(status)
	if x.r.Method == http.MethodHead {
		return nil, nil
	}
	count := &counterWriter{w: x.w}
	if multi {
		e = x.zipStream(count, entries)
	} else {
		e = x.streamItem(count, item, r)
	}
	state := "downloaded"
	if preview {
		state = "preview"
	} else if r.partial && (r.length != item.Size || r.start != 0) {
		state = "partial"
	}
	if e != nil {
		state = "interrupted"
	}
	if private {
		// Owner downloads are not public uses and do not notify the owner again.
		ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
		defer cancel()
		if multi {
			key = x.r.PathValue("batch")
		}
		_ = event(ctx, x.db, x.user, state, x.link.ID, key, count.n, "")
	} else {
		x.finishDownload(key, state, count.n)
	}
	if e != nil {
		panic(http.ErrAbortHandler)
	}
	return nil, nil
}
func (x *request) finishDownload(key, state string, n int64) {
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()
	complete, partial := 0, 0
	if state == "downloaded" {
		complete = 1
	} else if state != "preview" {
		partial = 1
	}
	_ = transact(ctx, x.db, func(tx *sql.Tx) error {
		_, e := tx.ExecContext(ctx, "UPDATE links SET bytes=bytes+$1,complete=complete+$2,partial=partial+$3 WHERE id=$4", n, complete, partial, x.link.ID)
		if e != nil {
			return e
		}
		return event(ctx, tx, "", state, x.link.ID, key, n, "")
	})
	if complete == 1 && x.link.Opt.Notify {
		x.downloadNotice(ctx, x.link, key, x.visitor)
	}
}

// Initial IDs are hex. Newly approved items have URL-safe base64 IDs.
var downloadID = regexp.MustCompile(`^[a-zA-Z0-9_-]{32}$`)

// For one file, use only its approved entry. The listing and ZIP still
// refresh the whole selection to include or remove eligible files.
func (x *request) singleDownload(key string) (downloadEntry, error) {
	var item downloadEntry
	if !downloadID.MatchString(key) {
		return item, notFound
	}
	switch x.link.Kind {
	case "send":
		err := x.db.QueryRowContext(x, `SELECT id,name,size,digest FROM files
 WHERE link=$1 AND id=$2 AND state='ready' AND NOT purged
 AND (SELECT count(*) FROM files WHERE link=$1 AND state='ready' AND NOT purged)=$3`,
			x.id(), key, x.link.Opt.Expected).Scan(&item.ID, &item.Name, &item.Size, &item.Stamp)
		return item, err
	case "share":
		o, err := x.approvedOriginal(key)
		if err != nil {
			return item, err
		}
		return downloadEntry{ID: o.ID, Name: o.Name, Size: o.Size, Stamp: o.stamp(), original: &o}, nil
	default:
		return item, forbidden
	}
}
