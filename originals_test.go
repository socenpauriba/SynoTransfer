package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"synotransfer/internal/nas"
)

func publicOriginal(t *testing.T, a *app, newFiles, automatic bool) *request {
	t.Helper()
	cfg, v, e := a.settings(t.Context())
	must(t, e)
	value, e := createLink(testRequest(a, t.Context(), "editor", linkInput{Kind: "share", SettingsRevision: v,
		Options: Options{Title: "Originals", Sources: []string{"/Studio/Originals"}, Protection: "open", Days: 7, Language: "ca", Brand: cfg.Brand, Automatic: automatic, IncludeNew: newFiles}}))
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
