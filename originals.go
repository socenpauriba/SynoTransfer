package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"path"
	"slices"
	"sort"

	"golang.org/x/text/cases"
	"synotransfer/internal/nas"
)

type Source struct {
	Path     string `json:"path"`
	Identity string `json:"identity"`
	Dir      bool   `json:"dir"`
}
type Original struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Path     string   `json:"path"`
	Identity string   `json:"identity"`
	Revision string   `json:"revision"`
	Size     int64    `json:"size"`
	Digest   string   `json:"digest"`
	Parts    []string `json:"parts"`
}

func (o Original) stamp() string { return sha(o.Identity + ":" + o.Revision + ":" + o.Digest) }

type Manifest struct {
	Roots   []Source   `json:"roots"`
	Entries []Original `json:"entries"`
}
type Change struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Size  int64  `json:"size"`
	Stamp string `json:"stamp"`
	Kind  string `json:"kind"`
}

func (a *app) readManifest(ctx context.Context, id string) (Manifest, error) {
	var m Manifest
	var data []byte
	e := a.db.QueryRowContext(ctx, "SELECT manifest FROM links WHERE id=$1", id).Scan(&data)
	if e == nil {
		e = json.Unmarshal(data, &m)
	}
	return m, e
}

// A File Station path and second-resolution times cannot establish content
// identity. Bind each outgoing range to the hash of its complete source blocks.
func (a *app) snapshot(ctx context.Context, g nas.Grant, n nas.Node, name, key string) (Original, error) {
	if !n.Read || n.Dir || n.Size > maxSize || !nas.Relative(name) {
		return Original{}, nas.Invalid
	}
	o := Original{ID: key, Name: name, Path: n.Path, Identity: n.Identity, Revision: n.Revision, Size: n.Size}
	h := sha256.New()
	if n.Size > 0 {
		in, e := a.store.Open(ctx, g, n.Path, 0, n.Size, n.Size)
		if e != nil {
			return Original{}, e
		}
		defer in.Close()
		buf := make([]byte, min(chunkSize, n.Size))
		for pos := int64(0); pos < n.Size; pos += chunkSize {
			b := buf[:min(n.Size-pos, chunkSize)]
			if _, e = io.ReadFull(in, b); e != nil {
				return Original{}, nas.Changed
			}
			sum := sha256.Sum256(b)
			o.Parts = append(o.Parts, hex.EncodeToString(sum[:]))
			h.Write(b)
		}
		var last [1]byte
		if extra, err := in.Read(last[:]); extra != 0 || err != io.EOF {
			return Original{}, nas.Changed
		}
	}
	check, e := a.store.Stat(ctx, g, n.Path)
	if e != nil || check.Revision != n.Revision {
		return Original{}, nas.Changed
	}
	o.Digest = hex.EncodeToString(h.Sum(nil))
	return o, nil
}

type sourceEntry struct {
	node nas.Node
	name string
}

func (a *app) walk(ctx context.Context, g nas.Grant, n nas.Node, alias string, out *[]sourceEntry, visits *int) error {
	*visits++
	if *visits > 50000 || !n.Dir && len(*out) >= 10000 || !nas.Relative(alias) {
		return fail(413, "count")
	}
	if !n.Dir {
		*out = append(*out, sourceEntry{n, alias})
		return nil
	}
	for offset := 0; offset < 50000; offset += 300 {
		page, total, e := a.store.List(ctx, g, n.Path, offset, 300)
		if e != nil {
			return e
		}
		if total > 50000 {
			return fail(413, "count")
		}
		for _, child := range page {
			if !child.Read || path.Dir(child.Path) != n.Path {
				continue
			}
			e = a.walk(ctx, g, child, alias+"/"+child.Name, out, visits)
			if e != nil && !errors.Is(e, nas.Denied) && !errors.Is(e, nas.Missing) {
				return e
			}
		}
		if offset+300 >= total {
			break
		}
	}
	return nil
}
func (a *app) enumerate(ctx context.Context, l Link, prior Manifest, initial bool) (nas.Grant, []Source, []sourceEntry, error) {
	m, ok := a.member(l.Owner)
	if !ok || !m.Publish {
		return nas.Grant{}, nil, nil, nas.Denied
	}
	settings, _, e := a.settings(ctx)
	if e != nil {
		return nas.Grant{}, nil, nil, e
	}
	var scope *Link
	if !initial {
		scope = &l
	}
	g, e := a.scopedGrant(ctx, l.Owner, scope)
	if e != nil {
		return g, nil, nil, e
	}
	var files []sourceEntry
	roots := []Source{}
	visits := 0
	names := map[string]bool{}
	for i, p := range l.Opt.Sources {
		if !nas.Allowed(p, settings.Roots) {
			return g, nil, nil, nas.Denied
		}
		node, e := a.store.Stat(ctx, g, p)
		if e != nil {
			return g, nil, nil, e
		}
		if !node.Read {
			return g, nil, nil, nas.Denied
		}
		src := Source{p, node.Identity, node.Dir}
		if !initial && (i >= len(prior.Roots) || prior.Roots[i] != src) {
			return g, nil, nil, nas.Changed
		}
		for _, prev := range roots {
			if nas.Inside(p, prev.Path) || nas.Inside(prev.Path, p) {
				return g, nil, nil, fail(400, "duplicate")
			}
		}
		roots = append(roots, src)
		alias := node.Name
		for i := 2; names[cases.Fold().String(alias)]; i++ {
			alias = decimal(int64(i)) + "-" + node.Name
		}
		names[cases.Fold().String(alias)] = true
		if e = a.walk(ctx, g, node, alias, &files, &visits); e != nil {
			return g, nil, nil, e
		}
	}
	sort.Slice(files, func(i, j int) bool { return files[i].node.Path < files[j].node.Path })
	return g, roots, files, nil
}
func (a *app) initialManifest(ctx context.Context, l Link) (Manifest, error) {
	release, e := a.slot(ctx)
	if e != nil {
		return Manifest{}, e
	}
	defer release()
	g, roots, files, e := a.enumerate(ctx, l, Manifest{}, true)
	if e != nil {
		return Manifest{}, e
	}
	m := Manifest{Roots: roots, Entries: []Original{}}
	for _, f := range files {
		o, e := a.snapshot(ctx, g, f.node, f.name, id())
		if e != nil {
			return Manifest{}, e
		}
		m.Entries = append(m.Entries, o)
	}
	return m, nil
}

// For a manual link, keep approved versions and expose only exact matches.
// New entries are independent of the update policy for existing originals.
func (a *app) refresh(ctx context.Context, l Link, approvals []string) ([]Original, []Change, error) {
	if l.Kind != "share" || !l.live() {
		return nil, nil, gone
	}
	x, visiting := ctx.(*request)
	visiting = visiting && x.public
	release, e := a.slot(ctx)
	if e != nil {
		return nil, nil, e
	}
	defer release()
	a.workMu.Lock()
	if _, busy := a.active[l.ID]; busy {
		a.workMu.Unlock()
		return nil, nil, fail(429, "busy")
	}
	a.active[l.ID] = struct{}{}
	a.workMu.Unlock()
	defer func() { a.workMu.Lock(); delete(a.active, l.ID); a.workMu.Unlock() }()
	prior, e := a.readManifest(ctx, l.ID)
	if e != nil {
		return nil, nil, e
	}
	g, roots, current, e := a.enumerate(ctx, l, prior, false)
	if e != nil {
		return nil, nil, e
	}
	old := map[string]Original{}
	for _, it := range prior.Entries {
		old[it.Path] = it
	}
	visible := []Original{}
	changes := []Change{}
	accepted := 0
	next := Manifest{Roots: roots, Entries: []Original{}}
	for _, entry := range current {
		n := entry.node
		before, known := old[n.Path]
		if known && before.Identity != n.Identity {
			known = false
		}
		if !known && !l.Opt.IncludeNew {
			continue
		}
		key := before.ID
		if !known {
			key = signed(a.vault.signing, "original:"+l.ID+":"+n.Path+":"+n.Identity)[:32]
		}
		if visiting && !l.Opt.Automatic && (!known || n.Revision != before.Revision) {
			// The owner has not approved this version. A visitor cannot see it,
			// so a visit must not read it from the NAS either.
			if known {
				next.Entries = append(next.Entries, before)
			}
			continue
		}
		actual := before
		// Small files are revalidated even on a same-second replacement. Large
		// files are independently verified again block-by-block on every download.
		// Repeated visits rely for a few minutes on the last complete check.
		small := n.Size <= 16<<20 && !(visiting && a.verified.recent(before))
		if !known || n.Revision != before.Revision || small || len(approvals) > 0 {
			actual, e = a.snapshot(ctx, g, n, entry.name, key)
			if errors.Is(e, nas.Denied) || errors.Is(e, nas.Missing) {
				continue
			}
			if e != nil {
				return nil, nil, e
			}
			a.verified.mark(actual)
		}
		if known && actual.Revision == before.Revision && actual.Digest != before.Digest {
			// A replacement is indistinguishable from an edit under this clock resolution.
			if !l.Opt.IncludeNew {
				continue
			}
			known = false
		}
		if !known || actual.stamp() != before.stamp() {
			kind := "modified"
			if !known {
				kind = "new"
			}
			stamp := signed(a.vault.signing, "approve:"+l.ID+":"+actual.Path+":"+actual.stamp())
			if !l.Opt.Automatic && !slices.Contains(approvals, stamp) {
				changes = append(changes, Change{key, actual.Name, actual.Size, stamp, kind})
				if known {
					next.Entries = append(next.Entries, before)
				}
				continue
			}
			if !l.Opt.Automatic {
				accepted++
			}
		}
		next.Entries = append(next.Entries, actual)
		visible = append(visible, actual)
	}
	if accepted != len(approvals) {
		return nil, nil, nas.Changed
	}
	if toJSON(prior) != toJSON(next) {
		r, e := a.db.ExecContext(ctx, `UPDATE links SET manifest=$1,changed=now() WHERE id=$2 AND revision=$3 AND state='active' AND (expires>now() OR expires IS NULL)`, toJSON(next), l.ID, l.Revision)
		if e != nil {
			return nil, nil, e
		}
		if n, _ := r.RowsAffected(); n != 1 {
			return nil, nil, gone
		}
	}
	return visible, changes, nil
}
func reviewChanges(x *request) (any, error) {
	l, e := getLink(x, x.db, x.id(), false)
	if e != nil || l.Owner != x.user {
		return nil, notFound
	}
	visible, changes, e := x.refresh(x, l, nil)
	return obj{"changes": changes, "count": len(visible)}, e
}
func approveChanges(x *request) (any, error) {
	var input struct{ Stamps []string }
	if x.read(&input) != nil || len(input.Stamps) == 0 || len(input.Stamps) > 10000 {
		return nil, invalid
	}
	l, e := getLink(x, x.db, x.id(), false)
	if e != nil || l.Owner != x.user || l.Opt.Automatic {
		return nil, forbidden
	}
	_, changes, e := x.refresh(x, l, input.Stamps)
	if e != nil {
		return nil, e
	}
	return obj{"changes": changes}, event(x, x.db, x.user, "approved", l.ID, "", int64(len(input.Stamps)), "")
}
func (a *app) checkOriginal(ctx context.Context, l Link, o Original) (nas.Grant, error) {
	s, _, e := a.settings(ctx)
	if e != nil || !nas.Allowed(o.Path, s.Roots) {
		return nas.Grant{}, nas.Denied
	}
	m, ok := a.member(l.Owner)
	if !ok || !m.Publish {
		return nas.Grant{}, nas.Denied
	}
	g, e := a.scopedGrant(ctx, l.Owner, &l)
	if e != nil {
		return g, e
	}
	n, e := a.store.Stat(ctx, g, o.Path)
	if e != nil {
		return g, e
	}
	if !n.Read || n.Dir || n.Size != o.Size || n.Identity != o.Identity || n.Revision != o.Revision {
		return g, nas.Changed
	}
	return g, nil
}

// Validate a download against the stored approval. A direct download URL
// must never grant a new approval or select the latest version implicitly.
func (x *request) approvedOriginal(key string) (Original, error) {
	var empty, o Original
	var roots []Source
	var rootJSON, entryJSON []byte
	err := x.db.QueryRowContext(x, `SELECT l.manifest->'roots',item
 FROM links l CROSS JOIN LATERAL jsonb_array_elements(l.manifest->'entries') AS m(item)
 WHERE l.id=$1 AND l.revision=$2 AND l.state='active' AND (l.expires IS NULL OR l.expires>now()) AND item->>'id'=$3`, x.id(), x.link.Revision, key).Scan(&rootJSON, &entryJSON)
	if err != nil {
		return empty, err
	}
	if json.Unmarshal(rootJSON, &roots) != nil || json.Unmarshal(entryJSON, &o) != nil || o.ID != key || !nas.Relative(o.Name) || len(x.link.Opt.Sources) != len(roots) {
		return empty, notFound
	}
	changed := fail(412, "changed")
	if o.stamp() != x.r.URL.Query().Get("v") {
		return empty, changed
	}
	g, err := x.checkOriginal(x, x.link, o)
	if errors.Is(err, nas.Changed) {
		return empty, changed
	}
	if err != nil {
		return empty, err
	}
	settings, _, err := x.settings(x)
	if err != nil {
		return empty, err
	}
	var matched bool
	for i, root := range roots {
		if !nas.Inside(o.Path, root.Path) {
			continue
		}
		if root.Path != x.link.Opt.Sources[i] || !nas.Allowed(root.Path, settings.Roots) {
			return empty, nas.Denied
		}
		if !root.Dir {
			if root.Path != o.Path || root.Identity != o.Identity {
				return empty, changed
			}
		} else {
			for p := path.Dir(o.Path); ; p = path.Dir(p) {
				if !nas.Inside(p, root.Path) {
					return empty, nas.Denied
				}
				node, e := x.store.Stat(x, g, p)
				if e != nil {
					return empty, e
				}
				if !node.Dir || !node.Read {
					return empty, nas.Denied
				}
				if p == root.Path {
					if node.Identity != root.Identity {
						return empty, changed
					}
					break
				}
			}
		}
		matched = true
		break
	}
	if !matched {
		return empty, nas.Denied
	}
	// A second-resolution filesystem clock cannot detect every edit.
	// Retain the same small-file preflight as the listing. Every streamed
	// block, including a partial range, is also verified before sending.
	// Range requests, which players and readers repeat, reuse a recent check.
	if o.Size <= 16<<20 && (x.r.Header.Get("Range") == "" || !x.verified.recent(o)) {
		n := nas.Node{Path: o.Path, Read: true, Revision: o.Revision, Identity: o.Identity, Size: o.Size}
		current, e := x.snapshot(x, g, n, o.Name, o.ID)
		if e != nil {
			return empty, e
		}
		if current.stamp() != o.stamp() {
			return empty, changed
		}
		x.verified.mark(o)
	}
	return o, nil
}
