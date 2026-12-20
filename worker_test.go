package main

import (
	"context"
	"database/sql"
	"errors"
	"io"
	"os"
	"path/filepath"
	"synotransfer/internal/nas"
	"testing"
)

type faultStorage struct {
	nas.Storage
	writes     int
	afterWrite bool
	lost       bool
	invisible  bool
}

func (s *faultStorage) Put(ctx context.Context, g nas.Grant, dir, name string, r io.Reader, n int64) error {
	s.writes++
	if s.afterWrite || !s.lost {
		if err := s.Storage.Put(ctx, g, dir, name, r, n); err != nil {
			return err
		}
	}
	if s.lost {
		return nas.Offline
	}
	return nil
}
func (s *faultStorage) Open(ctx context.Context, g nas.Grant, p string, o, n, size int64) (io.ReadCloser, error) {
	if s.invisible {
		return nil, nas.Offline
	}
	return s.Storage.Open(ctx, g, p, o, n, size)
}
func installSettings(t testing.TB, a *app, modify func(*Settings)) {
	t.Helper()
	s, _, e := a.settings(t.Context())
	must(t, e)
	modify(&s)
	if !a.validSettings(s) {
		t.Fatal("invalid fixture settings")
	}
	execSQL(t, a, "UPDATE settings SET config=$1,revision=revision+1", toJSON(s))
}
func TestPermissionChanges(t *testing.T) {
	for _, change := range []string{"creator", "service", "allowlist", "expired", "replaced", "disabled"} {
		t.Run(change, func(t *testing.T) {
			a := integration(t)
			l, guest := createFixture(t, a)
			destination := l.Opt.Destination
			stage(t, a, l, guest, "nested/film.mov", "test-abc")
			switch change {
			case "creator":
				a.cfg.SandboxACL["editor"][destination] = "r"
			case "service":
				a.cfg.SandboxACL["service"][destination] = "r"
			case "allowlist":
				installSettings(t, a, func(s *Settings) { s.Receive = []string{s.Inbox} })
			case "expired":
				execSQL(t, a, "UPDATE members SET valid_until=now() WHERE name='editor'")
			case "disabled":
				a.cfg.Team["editor"] = TeamMember{Disabled: true}
			case "replaced":
				p := filepath.Join(a.cfg.SandboxDir, destination)
				must(t, os.Rename(p, p+"-before"))
				must(t, os.Mkdir(p, 0700))
			}
			f := processOne(t, a, "pending")
			if f.Attempted || f.Purged || f.Destination != "" {
				t.Fatal("wrote data while unauthorized")
			}
			if !errors.Is(approve(t, a, f, "editor", "approve"), forbidden) {
				t.Fatal("member authorized a delivery")
			}
			if approve(t, a, f, "other", "approve") == nil {
				t.Fatal("administrator with read-only rights approved")
			}
			if change == "service" || change == "allowlist" || change == "replaced" {
				if approve(t, a, f, "admin", "approve") == nil {
					t.Fatal("approval bypassed destination or service checks")
				}
			} else {
				execSQL(t, a, "UPDATE links SET state='revoked' WHERE id=$1", l.ID)
				must(t, approve(t, a, f, "admin", "approve"))
				saved := processOne(t, a, "saved")
				if !saved.Purged || saved.Receipt == "" || saved.Approver != "admin" {
					t.Fatal("saved receipt missing")
				}
				if saved.Destination != destination+"/ST-"+f.Batch+"/"+f.Name {
					t.Fatal("destination changed")
				}
				body, err := os.ReadFile(filepath.Join(a.cfg.SandboxDir, saved.Destination))
				must(t, err)
				if string(body) != "test-abc" {
					t.Fatal("unexpected data")
				}
				if countRows(t, a, "SELECT count(*) FROM links WHERE id=$1 AND state='revoked'", l.ID) != 1 {
					t.Fatal("reactivated link")
				}
			}
		})
	}
}
func TestUncertainReceiptPreservesData(t *testing.T) {
	a := integration(t)
	store := &faultStorage{Storage: a.store, lost: true, afterWrite: true, invisible: true}
	a.store = store
	l, guest := createFixture(t, a)
	stage(t, a, l, guest, "a.bin", "written once")
	f := processOne(t, a, "uncertain")
	if !f.Attempted || f.Purged || f.Receipt != "" {
		t.Fatal("ambiguous response misclassified")
	}
	installSettings(t, a, func(s *Settings) { s.AutoDelete = true; s.KeepDays = 1 })
	execSQL(t, a, "UPDATE files SET pending_since=now()-interval '30 days',warned=now()-interval '29 days' WHERE id=$1", f.ID)
	must(t, a.cleanup(t.Context()))
	if reload(t, a, f).Purged || a.purge(t.Context(), f.ID) == nil {
		t.Fatal("lost unconfirmed file")
	}
	if approve(t, a, f, "admin", "approve") == nil {
		t.Fatal("blind retry allowed")
	}
	must(t, approve(t, a, f, "admin", "check"))
	processOne(t, a, "uncertain")
	store.invisible = false
	must(t, approve(t, a, f, "admin", "check"))
	saved := processOne(t, a, "saved")
	if saved.Receipt == "" || !saved.Purged || store.writes != 1 || saved.Digest != sha("written once") {
		t.Fatal("write replayed or not verified")
	}
	a.fileNotice(t.Context(), saved)
	a.fileNotice(t.Context(), saved)
	if countRows(t, a, "SELECT count(*) FROM outbox WHERE kind='received'") != 1 {
		t.Fatal("duplicate receipts")
	}
}
func TestCrashAfterIntent(t *testing.T) {
	a := integration(t)
	l, guest := createFixture(t, a)
	f := stage(t, a, l, guest, "only.bin", "preserve")
	execSQL(t, a, "UPDATE files SET attempted=true,state='delivering',destination=$1,digest=$2 WHERE id=$3", l.Opt.Destination+"/ST-"+f.Batch+"/"+f.Name, sha("preserve"), f.ID)
	store := &faultStorage{Storage: a.store}
	a.store = store
	must(t, a.singleInstance(t.Context()))
	f = processOne(t, a, "uncertain")
	if store.writes != 0 || f.Purged {
		t.Fatal("write repeated after restart")
	}
}
func TestRetentionAndWarning(t *testing.T) {
	a := integration(t)
	l, guest := createFixture(t, a)
	stage(t, a, l, guest, "only.bin", "test")
	a.cfg.SandboxACL["editor"][l.Opt.Destination] = "r"
	f := processOne(t, a, "pending")
	execSQL(t, a, "UPDATE files SET pending_since=now()-interval '90 days' WHERE id=$1", f.ID)
	must(t, a.cleanup(t.Context()))
	if reload(t, a, f).Purged || countRows(t, a, "SELECT count(*) FROM events WHERE action='retention_warning' AND item=$1", f.ID) != 1 {
		t.Fatal("no warning")
	}
	installSettings(t, a, func(s *Settings) { s.AutoDelete = true })
	must(t, a.cleanup(t.Context()))
	if reload(t, a, f).Purged {
		t.Fatal("did not wait after warning")
	}
	execSQL(t, a, "UPDATE files SET warned=now()-interval '2 days' WHERE id=$1", f.ID)
	must(t, a.cleanup(t.Context()))
	f = reload(t, a, f)
	if !f.Purged || f.State != "expired" || f.Reason != "retention" {
		t.Fatal("expired file retained")
	}
	if _, err := a.spool.Stat(f.ID); !os.IsNotExist(err) {
		t.Fatal("retained spool entry")
	}
}
func TestConcurrentWorkersAndCorruption(t *testing.T) {
	a := integration(t)
	l, guest := createFixture(t, a)
	f := stage(t, a, l, guest, "x", "text")
	first, e := a.claim(t.Context())
	must(t, e)
	if _, e = a.claim(t.Context()); !errors.Is(e, sql.ErrNoRows) {
		t.Fatal("file claimed twice")
	}
	must(t, os.WriteFile(filepath.Join(a.cfg.Staging, f.ID), []byte("more"), 0600))
	a.process(t.Context(), &first)
	f = reload(t, a, f)
	if f.State != "error" || f.Reason != "checksum" || f.Attempted || f.Purged {
		t.Fatal("unverified upload was not stopped")
	}
}
