package main

import (
	"archive/zip"
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"synotransfer/internal/nas"
)

func staffSession(t *testing.T, a *app, user string) string {
	t.Helper()
	cookie := ticket()
	execSQL(t, a, `INSERT INTO sessions(id,name,expires) VALUES($1,$2,now()+interval '1 hour')`, sha(cookie), user)
	return cookie
}

func deliveryGet(a *app, session, method, uri, partial string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, a.cfg.panelOrigin()+uri, nil)
	if session != "" {
		name, _ := (&request{app: a}).teamCookie()
		req.AddCookie(&http.Cookie{Name: name, Value: session})
	}
	if partial != "" {
		req.Header.Set("Range", partial)
	}
	w := httptest.NewRecorder()
	a.router(false).ServeHTTP(w, req)
	return w
}

func deliveredURL(f File) string {
	return "/api/links/" + f.Link + "/batches/" + f.Batch + "/download/"
}

func TestPrivateReceivedFiles(t *testing.T) {
	a := integration(t)
	l, visitor := createFixture(t, a)
	contents := map[string]string{"Work/a.txt": "first", "a.txt": "second", "empty.txt": ""}
	files := stageBatch(t, a, l, visitor, contents)
	for range files {
		processOne(t, a, "saved")
	}
	f := reload(t, a, files[0])
	if !f.Purged || f.SavedIdentity == "" || f.SavedRevision == "" {
		t.Fatal("missing verified delivery metadata")
	}
	owner := staffSession(t, a, l.Owner)
	another := staffSession(t, a, "admin")
	base := deliveredURL(f)
	for _, session := range []string{"", another, visitor} {
		for _, key := range []string{"all", f.ID} {
			w := deliveryGet(a, session, "GET", base+key, "")
			if w.Code != 401 && w.Code != 404 {
				t.Fatal("shared private download", w.Code)
			}
		}
	}
	other := stage(t, a, l, visitor, "separate.txt", "other")
	processOne(t, a, "saved")
	for _, uri := range []string{base + other.ID, deliveredURL(other) + f.ID, strings.Replace(base, l.ID, id(), 1) + "all", base + "bad", "/api/links/" + l.ID + "?batch=" + id()} {
		if w := deliveryGet(a, owner, "GET", uri, ""); w.Code != 404 {
			t.Fatalf("unbound selection %d", w.Code)
		}
	}
	page := deliveryGet(a, owner, "GET", "/api/links/"+l.ID+"?batch="+f.Batch, "")
	if page.Code != 200 || strings.Contains(page.Body.String(), other.Name) || !strings.Contains(page.Body.String(), f.Name) {
		t.Fatal("did not isolate the requested batch")
	}
	_, e := lifetimeChange(t, a, l, "revoke", nil)
	must(t, e)
	must(t, a.cleanup(t.Context()))
	a.cfg.SandboxACL[l.Owner][l.Opt.Destination] = "r"
	for _, file := range files {
		w := deliveryGet(a, owner, "GET", base+file.ID, "")
		if w.Code != 200 || w.Body.String() != contents[file.Name] || !strings.Contains(w.Header().Get("Content-Disposition"), "attachment") {
			t.Fatalf("private download %s failed: %d", file.Name, w.Code)
		}
	}
	w := deliveryGet(a, owner, "HEAD", base+"all", "")
	if w.Code != 200 || w.Body.Len() != 0 || w.Header().Get("Content-Type") != "application/zip" {
		t.Fatal("invalid ZIP headers")
	}
	stamp := strings.Trim(w.Header().Get("ETag"), `"`)
	w = deliveryGet(a, owner, "GET", base+"all?v="+stamp, "")
	z, e := zip.NewReader(bytes.NewReader(w.Body.Bytes()), int64(w.Body.Len()))
	must(t, e)
	if len(z.File) != len(contents) {
		t.Fatal("wrong number of ZIP entries")
	}
	for _, entry := range z.File {
		r, e := entry.Open()
		must(t, e)
		raw, e := io.ReadAll(r)
		r.Close()
		must(t, e)
		if expected, ok := contents[entry.Name]; !ok || string(raw) != expected {
			t.Fatal("ZIP data changed")
		}
	}
	if w = deliveryGet(a, owner, "GET", base+"all?v=old", ""); w.Code != 412 {
		t.Fatal("stale ZIP accepted")
	}
	if countRows(t, a, `SELECT count(*) FROM links WHERE id=$1 AND uses=2 AND complete=0 AND partial=0 AND bytes=0`, l.ID) != 1 ||
		countRows(t, a, "SELECT count(*) FROM outbox WHERE kind='download'") != 0 {
		t.Fatal("private activity consumed a public use or sent a second email")
	}
	a.cfg.SandboxACL[l.Owner][l.Opt.Destination] = ""
	if w = deliveryGet(a, owner, "GET", base+"all", ""); w.Code == 200 {
		t.Fatal("used the service account after owner lost access")
	}
}

func TestPrivateRangesAndLegacyData(t *testing.T) {
	a := integration(t)
	l, guest := createFixture(t, a)
	input := strings.Repeat("X", int(chunkSize)-2) + "abcdef"
	f := stage(t, a, l, guest, "original.png", input)
	processOne(t, a, "saved")
	owner := staffSession(t, a, l.Owner)
	uri := deliveredURL(f) + f.ID
	for _, legacy := range []bool{false, true} {
		if legacy {
			execSQL(t, a, "UPDATE files SET saved_identity='',saved_revision='' WHERE id=$1", f.ID)
			execSQL(t, a, "DELETE FROM chunks WHERE file=$1", f.ID)
		}
		w := deliveryGet(a, owner, "GET", uri, "bytes=4194302-4194306")
		if w.Code != 206 || w.Body.String() != "abcde" {
			t.Fatalf("partial download failed, legacy=%t, status=%d", legacy, w.Code)
		}
		w = deliveryGet(a, owner, "HEAD", uri+"?preview=1", "")
		if w.Code != 200 || w.Header().Get("Content-Type") != "image/png" || w.Body.Len() != 0 {
			t.Fatal("private preview headers")
		}
	}
	f = reload(t, a, f)
	p := filepath.Join(a.cfg.SandboxDir, f.Destination)
	must(t, os.WriteFile(p, []byte(strings.Repeat("Y", len(input))), 0600))
	if w := deliveryGet(a, owner, "GET", uri, "bytes=1-3"); w.Code != 409 {
		t.Fatal("legacy download did not verify the whole file")
	}
}

type onRead struct {
	io.ReadCloser
	change func()
}

func (s *onRead) Read(p []byte) (int, error) {
	n, e := s.ReadCloser.Read(p)
	if s.change != nil {
		s.change()
		s.change = nil
	}
	return n, e
}

type receiptReader struct {
	nas.Storage
	change func()
}

func (s *receiptReader) Open(ctx context.Context, g nas.Grant, p string, at, n, size int64) (io.ReadCloser, error) {
	if g.User != "editor" {
		return nil, nas.Denied
	}
	r, e := s.Storage.Open(ctx, g, p, at, n, size)
	if e != nil {
		return nil, e
	}
	return &onRead{r, s.change}, nil
}

func TestPrivateStreamStopsBeforeDisclosingChangedData(t *testing.T) {
	for _, cause := range []string{"logout", "read", "content", "moved", "expired"} {
		t.Run(cause, func(t *testing.T) {
			a := integration(t)
			l, guest := createFixture(t, a)
			f := stage(t, a, l, guest, "material.bin", "original")
			f = processOne(t, a, "saved")
			owner := staffSession(t, a, l.Owner)
			path := filepath.Join(a.cfg.SandboxDir, f.Destination)
			switch cause {
			case "moved":
				must(t, os.Rename(path, path+".old"))
				must(t, os.WriteFile(path, []byte("replaced"), 0600))
				if w := deliveryGet(a, owner, "GET", deliveredURL(f)+f.ID, ""); w.Code != 409 {
					t.Fatalf("wrong replacement status %d", w.Code)
				}
				return
			case "expired":
				execSQL(t, a, "UPDATE members SET valid_until=now() WHERE name='editor'")
				if w := deliveryGet(a, owner, "GET", deliveredURL(f)+f.ID, ""); w.Code != 409 {
					t.Fatal("used expired personal permission")
				}
				return
			case "content":
				info, e := os.Stat(path)
				must(t, e)
				must(t, os.WriteFile(path, []byte("modified"), 0600))
				must(t, os.Chtimes(path, info.ModTime(), info.ModTime()))
			}
			a.store = &receiptReader{a.store, func() {
				switch cause {
				case "read":
					a.cfg.SandboxACL[l.Owner][f.Destination] = ""
				case "logout":
					execSQL(t, a, "DELETE FROM sessions WHERE id=$1", sha(owner))
				}
			}}
			w := httptest.NewRecorder()
			req := httptest.NewRequest("GET", a.cfg.panelOrigin()+deliveredURL(f)+f.ID, nil)
			req.AddCookie(&http.Cookie{Name: sessionCookie, Value: owner})
			defer func() {
				if recover() != http.ErrAbortHandler || w.Body.Len() != 0 {
					t.Fatal("private transfer failed to stop before first unverified block")
				}
			}()
			a.router(false).ServeHTTP(w, req)
		})
	}
}

func TestOneBatchNotice(t *testing.T) {
	a := integration(t)
	ctx := t.Context()
	l, visitor := createFixture(t, a)
	member := a.cfg.Team[l.Owner]
	member.Admin = true
	a.cfg.Team[l.Owner] = member
	execSQL(t, a, "UPDATE members SET language='en' WHERE name='editor'")
	files := stageBatch(t, a, l, visitor, map[string]string{"test1.txt": "one", "test2.txt": "two", "test3.txt": "three"})
	first := processOne(t, a, "saved")
	if countRows(t, a, "SELECT count(*) FROM outbox") != 0 {
		t.Fatal("early notice")
	}
	a.cfg.SandboxACL[l.Owner][l.Opt.Destination] = "r"
	f := processOne(t, a, "pending")
	if countRows(t, a, "SELECT count(*) FROM outbox WHERE kind='received'") != 0 {
		t.Fatal("still delivering")
	}
	last := processOne(t, a, "pending")
	batch := files[0].Batch
	var wg sync.WaitGroup
	for range 6 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if e := a.batchNotice(ctx, batch); e != nil {
				t.Error(e)
			}
		}()
	}
	wg.Wait()
	must(t, a.cleanup(ctx))
	var seen int
	a.sendMail = func(_ context.Context, _ string, m Message) (string, error) {
		if m.To != member.Email {
			return "", nil
		}
		seen++
		if m.Kind != "received" || m.Saved != 1 || m.Total != 3 || m.Pending != 2 || m.URL != a.cfg.panelOrigin()+"/#links/"+l.ID+"/"+batch || m.Language != "en" {
			t.Fatal("wrong summary or duplicate admin alert")
		}
		v := a.render(m)
		for _, part := range []string{v.Text, v.HTML} {
			if !strings.Contains(part, "1 of 3") || !strings.Contains(part, "View files") || !strings.Contains(part, m.URL) || strings.Contains(part, "/l/") || strings.Contains(part, "{pending}") {
				t.Fatal("invalid private notice")
			}
		}
		return "", nil
	}
	for {
		e := a.sendOne(ctx)
		if errors.Is(e, sql.ErrNoRows) {
			break
		}
		must(t, e)
	}
	if seen != 1 {
		t.Fatalf("expected one summary for the owner, saw %d", seen)
	}
	owner := staffSession(t, a, l.Owner)
	w := deliveryGet(a, owner, "GET", deliveredURL(f)+"all", "")
	z, e := zip.NewReader(bytes.NewReader(w.Body.Bytes()), int64(w.Body.Len()))
	must(t, e)
	if len(z.File) != 1 || z.File[0].Name != first.Name {
		t.Fatal("ZIP includes pending material")
	}
	for _, v := range []File{f, last} {
		if w = deliveryGet(a, owner, "GET", deliveredURL(v)+v.ID, ""); w.Code != 404 {
			t.Fatal("served pending file")
		}
	}
	must(t, approve(t, a, f, "admin", "approve"))
	processOne(t, a, "saved")
	if countRows(t, a, "SELECT count(*) FROM outbox WHERE kind='received'") != 1 {
		t.Fatal("resolution sent a second summary")
	}
}

func TestBatchNoticeRecovery(t *testing.T) {
	for _, scenario := range []string{"disabled", "cancelled", "retry", "silent"} {
		t.Run(scenario, func(t *testing.T) {
			a := integration(t)
			l, guest := createFixture(t, a)
			if scenario == "disabled" {
				execSQL(t, a, "UPDATE members SET notify=false WHERE name='editor'")
			}
			if scenario == "silent" {
				x := testRequest(a, t.Context(), l.Owner, obj{"action": "edit", "title": l.Opt.Title, "notify": false, "revision": l.EditVersion})
				x.r.SetPathValue("id", l.ID)
				_, e := manageLink(x)
				must(t, e)
			}
			f := stage(t, a, l, guest, "cancel.txt", "test")
			execSQL(t, a, "UPDATE files SET state='cancelled' WHERE id=$1", f.ID)
			if scenario == "retry" {
				execSQL(t, a, `CREATE FUNCTION fail_mail() RETURNS trigger LANGUAGE plpgsql AS $$BEGIN RAISE EXCEPTION 'fixture'; END;$$;CREATE TRIGGER mail_error BEFORE INSERT ON outbox FOR EACH ROW EXECUTE FUNCTION fail_mail()`)
				if a.batchNotice(t.Context(), f.Batch) == nil {
					t.Fatal("queue failure lost")
				}
				execSQL(t, a, `DROP TRIGGER mail_error ON outbox`)
			}
			must(t, a.cleanup(t.Context()))
			if scenario == "disabled" || scenario == "silent" {
				if countRows(t, a, "SELECT count(*) FROM outbox") != 0 {
					t.Fatal("ignored notification preference")
				}
				return
			}
			var id, box string
			must(t, a.db.QueryRow("SELECT id,payload FROM outbox WHERE kind='received'").Scan(&id, &box))
			raw, e := a.vault.open("mail:"+id, box)
			must(t, e)
			var m Message
			must(t, json.Unmarshal(raw, &m))
			if m.Total != 1 || m.Saved != 0 || m.Pending != 0 || !strings.Contains(a.render(m).Text, "Sense completar") {
				t.Fatal("missing incomplete result")
			}
		})
	}
}
