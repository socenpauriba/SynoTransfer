package main

import (
	"net/http"

	"synotransfer/internal/nas"
)

// A closed request stops public uploads. It does not own the delivered
// originals. Only its signed-in owner can read them with their own NAS grant.
func receivedDownload(x *request) (any, error) {
	batch, key := x.r.PathValue("batch"), x.r.PathValue("file")
	if x.public || !idPattern.MatchString(batch) || key != "all" && !idPattern.MatchString(key) {
		return nil, notFound
	}
	l, err := getLink(x, x.db, x.id(), false)
	if err != nil || l.Kind != "request" || x.user != l.Owner {
		return nil, notFound
	}
	x.link = l
	release, err := x.slot(x)
	if err != nil {
		return nil, err
	}
	defer release()
	files, err := collectFiles(x, x.db, `link=$1 AND batch=$2 AND state='saved' AND attempted
 AND receipt<>'' AND ($3='all' OR id=$3)`, l.ID, batch, key)
	if err != nil {
		return nil, err
	}
	if len(files) == 0 {
		return nil, notFound
	}
	s, err := x.storageSettings(x, l.Opt.Destination)
	if err != nil {
		return nil, err
	}
	if !nas.Allowed(l.Opt.Destination, s.Receive) {
		return nil, forbidden
	}
	g, err := x.grant(x, x.user)
	if err != nil {
		return nil, err
	}
	if err = x.store.Validate(x, g); err != nil {
		return nil, err
	}
	base, err := x.store.Stat(x, g, l.Opt.Destination)
	if err != nil {
		return nil, err
	}
	if !base.Dir || !base.Read || base.Identity == "" || base.Identity != l.Opt.DestinationID || base.Path != l.Opt.Destination {
		return nil, forbidden
	}
	entries := make([]downloadEntry, 0, len(files))
	for i := range files {
		f := &files[i]
		if !nas.Relative(f.Name) || !digestPattern.MatchString(f.Digest) {
			return nil, nas.Changed
		}
		if err = x.checkFolderChain(x, g, l, f); err != nil {
			return nil, err
		}
		n, e := x.store.Stat(x, g, f.Destination)
		if e != nil {
			return nil, e
		}
		if !n.Read || n.Dir || n.Path != f.Destination || n.Size != f.Size || n.Identity == "" || n.Revision == "" {
			return nil, nas.Changed
		}
		d := downloadEntry{ID: f.ID, Name: f.Name, Size: f.Size, Stamp: f.Digest, received: f}
		if f.SavedIdentity == "" || f.SavedRevision == "" {
			// Pre-upgrade files kept the whole digest but no block checksums.
			// Verify once before emitting even a range, then verify every block.
			if x.r.Method != http.MethodHead {
				o, e := x.snapshot(x, g, n, f.Name, f.ID)
				if e != nil {
					return nil, e
				}
				if !equal(o.Digest, f.Digest) {
					return nil, nas.Changed
				}
				d.original = &o
			}
			f.SavedIdentity, f.SavedRevision = n.Identity, n.Revision
		} else if f.SavedIdentity != n.Identity || f.SavedRevision != n.Revision {
			return nil, nas.Changed
		}
		entries = append(entries, d)
	}
	item := entries[0]
	if key == "all" {
		item = downloadEntry{ID: key, Name: "SynoTransfer-" + batch[:8] + ".zip", Stamp: zipSig(entries)}
	}
	if stamp := x.r.URL.Query().Get("v"); stamp != "" && stamp != item.Stamp {
		return nil, fail(412, "changed")
	}
	return x.servePayload(item, entries)
}

// Repeat the session, ACL and identity checks before each block. This path
// deliberately cannot use a service account or a retained link grant.
func (x *request) checkReceipt(f *File) (nas.Grant, error) {
	var none nas.Grant
	if x.public || x.link.Kind != "request" || x.link.ID != f.Link || f.Batch != x.r.PathValue("batch") || f.State != "saved" {
		return none, forbidden
	}
	if err := x.authenticate(); err != nil {
		return none, err
	}
	if x.user != x.link.Owner {
		return none, forbidden
	}
	g, err := x.grant(x, x.user)
	if err != nil {
		return none, err
	}
	n, err := x.store.Stat(x, g, f.Destination)
	if err != nil {
		return none, err
	}
	if n.Dir || !n.Read || n.Path != f.Destination || n.Size != f.Size || n.Identity != f.SavedIdentity || n.Revision != f.SavedRevision {
		return none, nas.Changed
	}
	return g, nil
}
