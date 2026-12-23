package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"testing"

	"synotransfer/internal/nas"
)

func publicOriginal(t *testing.T, a *app, newFiles, automatic bool) *request {
	t.Helper()
	return publicSelection(t, a, newFiles, automatic, "/Studio/Originals")
}
func publicSelection(t *testing.T, a *app, newFiles, automatic bool, sources ...string) *request {
	t.Helper()
	cfg, v, e := a.settings(t.Context())
	must(t, e)
	value, e := createLink(testRequest(a, t.Context(), "editor", linkInput{Kind: "share", SettingsRevision: v,
		Options: Options{Title: "Originals", Sources: sources, Protection: "open", Days: 7, Language: "ca", Brand: cfg.Brand, Automatic: automatic, IncludeNew: newFiles}}))
	must(t, e)
	l := value.(Link)
	guest := ticket()
	execSQL(t, a, "INSERT INTO visitors(id,link,revision,expires) VALUES($1,$2,1,now()+interval '1 hour')", sha(guest), l.ID)
	x := testRequest(a, t.Context(), "", nil)
	x.public = true
	x.r.SetPathValue("id", l.ID)
	x.r.AddCookie(&http.Cookie{Name: "st_guest", Value: guest})
	must(t, x.authorize(false))
	return x
}
func fixtureOriginal(t *testing.T, a *app, name string, content []byte) string {
	t.Helper()
	p := filepath.Join(a.cfg.SandboxDir, "Studio", "Originals", name)
	must(t, os.WriteFile(p, content, 0600))
	return p
}

type firstBlock struct {
	written int
	after   func()
}

func (w *firstBlock) Write(b []byte) (int, error) {
	w.written += len(b)
	if w.after != nil {
		w.after()
		w.after = nil
	}
	return len(b), nil
}
func TestSourceChangeWhileDownloading(t *testing.T) {
	for _, tc := range []string{"same-size", "revoked", "permission"} {
		t.Run(tc, func(t *testing.T) {
			a := integration(t)
			path := fixtureOriginal(t, a, "source.bin", bytes.Repeat([]byte{1}, int(chunkSize+64)))
			x := publicOriginal(t, a, true, true)
			entries, e := x.downloadEntries()
			must(t, e)
			if len(entries) != 1 {
				t.Fatal("no original")
			}
			w := firstBlock{after: func() {
				switch tc {
				case "same-size":
					// Preserve the timestamp to exercise the block check independently of metadata.
					info, e := os.Stat(path)
					must(t, e)
					file, e := os.OpenFile(path, os.O_WRONLY, 0)
					must(t, e)
					_, e = file.WriteAt([]byte{2}, chunkSize)
					must(t, e)
					must(t, file.Close())
					must(t, os.Chtimes(path, info.ModTime(), info.ModTime()))
				case "revoked":
					execSQL(t, a, "UPDATE links SET state='revoked' WHERE id=$1", x.id())
				case "permission":
					a.cfg.SandboxACL["editor"]["/Studio/Originals/source.bin"] = ""
				}
			}}
			e = x.streamItem(&w, entries[0], interval{0, entries[0].Size, false})
			if e == nil || int64(w.written) != chunkSize {
				t.Fatalf("transmitted an unauthorized block: %d", w.written)
			}
			if tc == "same-size" && !errors.Is(e, badContent) {
				t.Fatalf("expected a checksum stop, got %v", e)
			}
		})
	}
}
func TestUnlistedOriginals(t *testing.T) {
	a := integration(t)
	fixtureOriginal(t, a, "visible.txt", []byte("visible"))
	for _, automatic := range []bool{false, true} {
		for _, include := range []bool{false, true} {
			x := publicOriginal(t, a, include, automatic)
			hidden := id() + ".txt"
			fixtureOriginal(t, a, hidden, []byte("not shared"))
			a.cfg.SandboxACL["editor"]["/Studio/Originals/"+hidden] = ""
			visible, changes, e := a.refresh(t.Context(), x.link, nil)
			must(t, e)
			if len(visible) != 1 || visible[0].Name != "Originals/visible.txt" || len(changes) != 0 {
				t.Fatal("unauthorized filename visible")
			}
			a.cfg.SandboxACL["editor"]["/Studio/Originals/visible.txt"] = ""
			docs, e := x.downloadEntries()
			must(t, e)
			if len(docs) != 0 {
				t.Fatal("lost access not applied")
			}
			delete(a.cfg.SandboxACL["editor"], "/Studio/Originals/visible.txt")
		}
	}
	m := a.cfg.Team["editor"]
	m.Publish = false
	a.cfg.Team["editor"] = m
	_, e := a.initialManifest(t.Context(), Link{Owner: "editor", Opt: Options{Sources: []string{"/Studio/Originals"}}})
	if !errors.Is(e, nas.Denied) {
		t.Fatalf("read-only grant incorrectly conveyed publishing rights: %v", e)
	}
}

type tracedStorage struct {
	nas.Storage
	paths []string
}

func (s *tracedStorage) Open(ctx context.Context, g nas.Grant, p string, o, n, size int64) (io.ReadCloser, error) {
	s.paths = append(s.paths, p)
	return s.Storage.Open(ctx, g, p, o, n, size)
}
func TestDirectOriginal(t *testing.T) {
	a := integration(t)
	target := fixtureOriginal(t, a, "a.txt", []byte("revision A"))
	fixtureOriginal(t, a, "b.txt", []byte("sibling"))
	x := publicOriginal(t, a, true, false)
	entries, e := x.downloadEntries()
	must(t, e)
	selected := entries[0]
	x.r.URL.RawQuery = "v=" + selected.Stamp
	spy := &tracedStorage{Storage: a.store}
	a.store = spy
	d, e := x.singleDownload(selected.ID)
	must(t, e)
	if len(spy.paths) != 1 || spy.paths[0] != "/Studio/Originals/a.txt" || d.Name != selected.Name {
		t.Fatal("read an unrelated original")
	}
	a.cfg.SandboxACL["editor"]["/Studio/Originals"] = ""
	a.cfg.SandboxACL["editor"]["/Studio/Originals/a.txt"] = "r"
	if _, e := x.singleDownload(selected.ID); e == nil {
		t.Fatal("lost access to root")
	}
	delete(a.cfg.SandboxACL["editor"], "/Studio/Originals")
	info, e := os.Stat(target)
	must(t, e)
	fixtureOriginal(t, a, "a.txt", []byte("revision B"))
	must(t, os.Chtimes(target, info.ModTime(), info.ModTime()))
	if _, e := x.singleDownload(selected.ID); asProblem(e).status != 412 {
		t.Fatalf("obsolete direct URL %v", e)
	}
	must(t, os.Rename(filepath.Dir(target), filepath.Dir(target)+"-old"))
	must(t, os.Mkdir(filepath.Dir(target), 0700))
	must(t, os.Rename(filepath.Join(filepath.Dir(target)+"-old", "a.txt"), target))
	fixtureOriginal(t, a, "a.txt", []byte("revision A"))
	must(t, os.Chtimes(target, info.ModTime(), info.ModTime()))
	if _, e := x.singleDownload(selected.ID); asProblem(e).status != 412 {
		t.Fatalf("replaced folder %v", e)
	}
}

func addSourceShare(t *testing.T, a *app, root string) string {
	t.Helper()
	p := filepath.Join(a.cfg.SandboxDir, root)
	must(t, os.MkdirAll(p, 0700))
	for _, account := range []string{"editor", "service"} {
		a.cfg.SandboxACL[account][root] = "r"
	}
	return p
}

func sourcePaths(t *testing.T, a *app, member, p string) []string {
	t.Helper()
	x := testRequest(a, t.Context(), member, nil)
	x.r.URL.RawQuery = url.Values{"mode": {"browse"}, "path": {p}}.Encode()
	result, err := browse(x)
	must(t, err)
	var paths []string
	for _, n := range result.(obj)["nodes"].([]obj) {
		paths = append(paths, n["path"].(string))
	}
	return paths
}

func TestSourceDiscoveryPolicy(t *testing.T) {
	a := integration(t)
	ctx := t.Context()
	cfg, _, err := a.settings(ctx)
	must(t, err)
	cfg.AutoSources = true
	if a.validSettings(cfg) {
		t.Fatal("installation did not opt in")
	}
	a.cfg.NAS.DiscoverShares = true
	if defaults(a.cfg).AutoSources {
		t.Fatal("destination discovery implicitly enabled publishing")
	}
	for _, invalid := range []string{"", "Client", "/", "/Client/../Other", "/Client/#recycle", "/Client/"} {
		cfg.ExcludedSources = []string{invalid}
		if a.validSettings(cfg) {
			t.Fatal("invalid source exclusion", invalid)
		}
	}
	cfg.ExcludedSources = make([]string, 101)
	for i := range cfg.ExcludedSources {
		cfg.ExcludedSources[i] = "/Other"
	}
	if a.validSettings(cfg) {
		t.Fatal("unbounded exclusion list")
	}
	installSettings(t, a, func(s *Settings) { s.AutoShares = true })
	addSourceShare(t, a, "/Archive")
	if paths := sourcePaths(t, a, "editor", ""); len(paths) != 1 || paths[0] != "/Studio" {
		t.Fatal("receiving expanded publishing", paths)
	}
	installSettings(t, a, func(s *Settings) {
		s.AutoSources = true
		s.AutoShares = false
		s.ExcludedSources = []string{"/Hidden", "/Archive/Secret"}
	})
	for _, p := range []string{"/Hidden", "/HOMES", "/Home", "/docker", "/@system", "/#other", "/Personal", "/ServiceOnly"} {
		addSourceShare(t, a, p)
	}
	a.cfg.SandboxACL["service"]["/Personal"] = ""
	a.cfg.SandboxACL["editor"]["/ServiceOnly"] = ""
	if paths := sourcePaths(t, a, "editor", ""); len(paths) != 2 || paths[0] != "/Studio" || paths[1] != "/Archive" {
		t.Fatal("wrong folders", paths)
	}
	// Adding a new share and changing its ACL takes effect on the next browse.
	addSourceShare(t, a, "/New")
	if paths := sourcePaths(t, a, "editor", ""); len(paths) != 3 || paths[2] != "/New" {
		t.Fatal("did not find new read-only share", paths)
	}
	if _, _, err := a.canReceive(ctx, "editor", "/New", ""); !errors.Is(err, nas.Denied) {
		t.Fatal("publishing expanded receiving", err)
	}
	a.cfg.SandboxACL["service"]["/New"] = ""
	if paths := sourcePaths(t, a, "editor", ""); len(paths) != 2 {
		t.Fatal("service lost access", paths)
	}
	m := a.cfg.Team["editor"]
	m.Publish = false
	a.cfg.Team["editor"] = m
	if paths := sourcePaths(t, a, "editor", ""); len(paths) != 1 || paths[0] != "/Studio" {
		t.Fatal("extra sources without publishing rights", paths)
	}
	m.Publish = true
	a.cfg.Team["editor"] = m
	info, err := me(testRequest(a, ctx, "editor", nil))
	must(t, err)
	if len(info.(obj)["settings"].(Settings).ExcludedSources) != 0 {
		t.Fatal("private excluded paths in member profile")
	}
	// Narrowing the dashboard scope cannot expose the rest of the configured share.
	installSettings(t, a, func(s *Settings) { s.Roots = []string{s.Inbox}; s.Receive = []string{s.Inbox} })
	if paths := sourcePaths(t, a, "editor", ""); len(paths) != 2 || paths[0] != "/Studio/Inbox" {
		t.Fatal("broadened fixed scope", paths)
	}
	if _, err := a.initialManifest(ctx, Link{Owner: "editor", Opt: Options{Sources: []string{"/Studio/Project"}}}); !errors.Is(err, nas.Denied) {
		t.Fatal("bypassed fixed scope", err)
	}
	a.cfg.NAS.DiscoverShares = false
	if paths := sourcePaths(t, a, "editor", ""); len(paths) != 1 || paths[0] != "/Studio/Inbox" {
		t.Fatal("installation switch ignored", paths)
	}
}

func TestDiscoveredOriginals(t *testing.T) {
	a := integration(t)
	ctx := t.Context()
	a.cfg.NAS.DiscoverShares = true
	installSettings(t, a, func(s *Settings) { s.AutoSources = true; s.ExcludedSources = []string{"/Archive/pRiVaTe"} })
	root := addSourceShare(t, a, "/Archive")
	for _, name := range []string{"Client", "Private", "Private2", "TeamOnly", "ServiceOnly"} {
		must(t, os.Mkdir(filepath.Join(root, name), 0700))
		must(t, os.WriteFile(filepath.Join(root, name, "example.txt"), []byte(name), 0600))
	}
	a.cfg.SandboxACL["editor"]["/Archive/ServiceOnly"] = ""
	a.cfg.SandboxACL["service"]["/Archive/TeamOnly"] = ""
	must(t, os.WriteFile(filepath.Join(root, "Client", "blocked.txt"), []byte("blocked"), 0600))
	a.cfg.SandboxACL["service"]["/Archive/Client/blocked.txt"] = ""
	if paths := sourcePaths(t, a, "editor", "/Archive"); len(paths) != 2 || paths[0] != "/Archive/Client" || paths[1] != "/Archive/Private2" {
		t.Fatal("inaccessible folder visible", paths)
	}
	if paths := sourcePaths(t, a, "editor", "/Archive/Client"); len(paths) != 1 || paths[0] != "/Archive/Client/example.txt" {
		t.Fatal("inaccessible file visible", paths)
	}
	// A more specific file grant must not bypass a denied ancestor.
	a.cfg.SandboxACL["editor"]["/Archive/ServiceOnly/example.txt"] = "r"
	a.cfg.SandboxACL["service"]["/Archive/TeamOnly/example.txt"] = "r"
	for _, p := range []string{"/Archive/Private", "/Archive/Private/example.txt", "/Archive/ServiceOnly/example.txt", "/Archive/TeamOnly/example.txt", "/Archive/Client/blocked.txt"} {
		_, err := a.initialManifest(ctx, Link{Owner: "editor", Opt: Options{Sources: []string{p}}})
		if !errors.Is(err, nas.Denied) {
			t.Fatal("direct selection should fail", p, err)
		}
	}
	x := publicSelection(t, a, true, true, "/Archive")
	entries, err := x.downloadEntries()
	must(t, err)
	if len(entries) != 2 || entries[0].Name != "Archive/Client/example.txt" || entries[1].Name != "Archive/Private2/example.txt" {
		t.Fatal("wrong recursive listing")
	}
	var zip bytes.Buffer
	must(t, x.zipStream(&zip, entries))
	if !bytes.Contains(zip.Bytes(), []byte("Archive/Client/example.txt")) || bytes.Contains(zip.Bytes(), []byte("blocked.txt")) {
		t.Fatal("wrong archive")
	}
	d := entries[0]
	x.r.URL.RawQuery = "v=" + d.Stamp
	direct, err := x.singleDownload(d.ID)
	must(t, err)
	var out bytes.Buffer
	must(t, x.streamItem(&out, direct, interval{1, 3, true}))
	if out.String() != "lie" {
		t.Fatal("range contents")
	}
	// Recheck both identities on an existing public URL and before streaming.
	for _, account := range []string{"editor", "service"} {
		for _, p := range []string{"/Archive", "/Archive/Client", "/Archive/Client/example.txt"} {
			rights := a.cfg.SandboxACL[account]
			previous, present := rights[p]
			rights[p] = ""
			if _, err = x.singleDownload(d.ID); err == nil {
				t.Fatal("direct access after ACL loss", account, p)
			}
			if err = x.streamItem(io.Discard, direct, interval{0, direct.Size, false}); err == nil {
				t.Fatal("stream after ACL loss", account, p)
			}
			if err = x.zipStream(io.Discard, entries); err == nil {
				t.Fatal("zip after ACL loss", account, p)
			}
			if present {
				rights[p] = previous
			} else {
				delete(rights, p)
			}
			if _, err = x.singleDownload(d.ID); err != nil {
				t.Fatal("did not recover", account, p, err)
			}
		}
	}
	installSettings(t, a, func(s *Settings) { s.ExcludedSources = append(s.ExcludedSources, "/Archive/Client") })
	if _, err = x.singleDownload(d.ID); err == nil {
		t.Fatal("exclusion not enforced on direct download")
	}
	left, err := x.downloadEntries()
	must(t, err)
	if len(left) != 1 || left[0].Name != "Archive/Private2/example.txt" {
		t.Fatal("new exclusion not applied")
	}
	installSettings(t, a, func(s *Settings) { s.AutoSources = false })
	if _, err = x.downloadEntries(); !errors.Is(err, nas.Denied) {
		t.Fatal("source discovery disabled", err)
	}
}

func TestDiscoveredSourceStopsDuringTransfer(t *testing.T) {
	for _, cause := range []string{"member", "service", "admin"} {
		t.Run(cause, func(t *testing.T) {
			a := integration(t)
			a.cfg.NAS.DiscoverShares = true
			installSettings(t, a, func(s *Settings) { s.AutoSources = true })
			root := addSourceShare(t, a, "/Other")
			must(t, os.WriteFile(filepath.Join(root, "file.bin"), bytes.Repeat([]byte{1}, int(chunkSize+123)), 0600))
			x := publicSelection(t, a, false, false, "/Other/file.bin")
			entries, err := x.downloadEntries()
			must(t, err)
			if len(entries) != 1 {
				t.Fatal("no entry")
			}
			w := firstBlock{after: func() {
				switch cause {
				case "member":
					a.cfg.SandboxACL["editor"]["/Other/file.bin"] = ""
				case "service":
					a.cfg.SandboxACL["service"]["/Other/file.bin"] = ""
				case "admin":
					installSettings(t, a, func(s *Settings) { s.AutoSources = false })
				}
			}}
			if err = x.streamItem(&w, entries[0], interval{0, entries[0].Size, false}); err == nil || int64(w.written) != chunkSize {
				t.Fatal("data sent after permission change", w.written, err)
			}
		})
	}
}

type sourceProbe struct {
	*nas.Sandbox
	discoveries, opens int
	expireOnce         bool
	unavailable        bool
	mismatch           string
}

func (s *sourceProbe) ReadableShares(ctx context.Context, g nas.Grant) ([]string, error) {
	s.discoveries++
	if g.User != "service" {
		return nil, nas.Denied
	}
	if s.expireOnce {
		s.expireOnce = false
		return nil, nas.Expired
	}
	if s.unavailable {
		return nil, nas.Offline
	}
	return s.Sandbox.ReadableShares(ctx, g)
}
func (s *sourceProbe) Stat(ctx context.Context, g nas.Grant, p string) (nas.Node, error) {
	n, err := s.Sandbox.Stat(ctx, g, p)
	if g.User == "service" && p == s.mismatch {
		n.Identity = "different"
	}
	return n, err
}
func (s *sourceProbe) Open(ctx context.Context, g nas.Grant, p string, at, n, total int64) (io.ReadCloser, error) {
	if g.User != "editor" {
		return nil, nas.Denied
	}
	s.opens++
	return s.Sandbox.Open(ctx, g, p, at, n, total)
}
func TestSourceDiscoveryReadsAsMember(t *testing.T) {
	a := integration(t)
	a.cfg.NAS.DiscoverShares = true
	installSettings(t, a, func(s *Settings) { s.AutoSources = true })
	dir := addSourceShare(t, a, "/Materials")
	must(t, os.WriteFile(filepath.Join(dir, "film.bin"), bytes.Repeat([]byte{7}, int(2*chunkSize+17)), 0600))
	probe := &sourceProbe{Sandbox: a.store.(*nas.Sandbox), expireOnce: true}
	a.store = probe
	x := publicSelection(t, a, true, true, "/Materials")
	if probe.discoveries != 2 || probe.opens != 1 {
		t.Fatal("expired service session not renewed or file not read by member")
	}
	files, err := x.downloadEntries()
	must(t, err)
	if len(files) != 1 {
		t.Fatal("no files")
	}
	d := files[0]
	probe.discoveries = 0
	must(t, x.streamItem(io.Discard, d, interval{0, d.Size, false}))
	if probe.discoveries != 1 {
		t.Fatal("repeated listing during stream", probe.discoveries)
	}
	x.r.URL.RawQuery = "v=" + d.Stamp
	probe.mismatch = "/Materials/film.bin"
	if _, err := x.singleDownload(d.ID); err == nil {
		t.Fatal("service sees another file")
	}
	probe.mismatch = ""
	probe.unavailable = true
	if _, err := x.singleDownload(d.ID); !errors.Is(err, nas.Offline) {
		t.Fatal("reused a previous request's folder list", err)
	}
	if _, err := x.downloadEntries(); !errors.Is(err, nas.Offline) {
		t.Fatal("listed without discovery", err)
	}
	// Fixed sources remain independent from optional service discovery.
	fixtureOriginal(t, a, "local.txt", []byte("ok"))
	fixed := publicOriginal(t, a, true, true)
	got, err := fixed.downloadEntries()
	must(t, err)
	if len(got) != 1 {
		t.Fatal("lost fixed root")
	}
}
