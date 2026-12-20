package main

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"runtime"
	"testing"
	"time"
)

func TestUpdateAdmission(t *testing.T) {
	a := &app{}
	if !a.updates.begin() {
		t.Fatal("initial work denied")
	}
	if got := a.prepareUpdate(t.Context()); got != "busy" {
		t.Fatalf("active work: %s", got)
	}
	a.updates.end()
	a.updates.until = time.Now().Add(time.Minute)
	rec := httptest.NewRecorder()
	a.endpoint(true, guest, func(x *request) (any, error) { t.Fatal("work started during update"); return nil, nil })(rec, httptest.NewRequest("GET", "/test", nil))
	if rec.Code != http.StatusServiceUnavailable || rec.Header().Get("Retry-After") == "" {
		t.Fatal(rec.Code)
	}
	if a.processOne(t.Context()) || a.sendOne(t.Context()) == nil || a.cleanup(t.Context()) != nil {
		t.Fatal("background work during update")
	}
	a.updates.until = time.Now().Add(-time.Second)
	if !a.updates.begin() {
		t.Fatal("expired lease should not prevent service")
	}
	a.updates.end()
}

func TestUpdateWaitsForDelivery(t *testing.T) {
	a := integration(t)
	l, guestID := createFixture(t, a)
	f := stage(t, a, l, guestID, "result.txt", "test")
	for _, state := range []string{"verifying", "delivering", "uploading"} {
		execSQL(t, a, "UPDATE files SET state=$1,changed=now() WHERE id=$2", state, f.ID)
		if got := a.prepareUpdate(t.Context()); got != "busy" {
			t.Fatalf("%s: %s", state, got)
		}
	}
	execSQL(t, a, "UPDATE files SET changed=now()-interval '3 minutes' WHERE id=$1", f.ID)
	cancelled, cancel := context.WithCancel(t.Context())
	cancel()
	if got := a.prepareUpdate(cancelled); got != "error" {
		t.Fatal("unsafe update on database error", got)
	}
	if got := a.prepareUpdate(t.Context()); got != "ready" {
		t.Fatal("idle", got)
	}
	if a.updates.begin() {
		t.Fatal("new work admitted while stopping")
	}
	if got := a.prepareUpdate(t.Context()); got != "busy" {
		t.Fatal("second update", got)
	}
}

func TestUpdateContainerSocket(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("Linux container namespace")
	}
	a := integration(t)
	listener, err := a.updateListener(t.Context())
	must(t, err)
	defer listener.Close()
	check := func(expected string) {
		t.Helper()
		conn, err := net.DialTimeout("unix", updateSocket, time.Second)
		must(t, err)
		defer conn.Close()
		must(t, conn.SetDeadline(time.Now().Add(4*time.Second)))
		b, err := io.ReadAll(conn)
		must(t, err)
		if string(b) != expected {
			t.Fatalf("expected %s, got %q", expected, b)
		}
	}
	if !a.updates.begin() {
		t.Fatal("initial work denied")
	}
	check("busy")
	a.updates.end()
	check("ready")
	check("busy")
}

func TestUpdateDuringResponse(t *testing.T) {
	a := integration(t)
	entered, finish, done := make(chan struct{}), make(chan struct{}), make(chan struct{})
	handle := a.endpoint(true, guest, func(x *request) (any, error) {
		_, err := io.WriteString(x.w, "first chunk")
		close(entered)
		<-finish
		if err != nil {
			return nil, err
		}
		_, err = io.WriteString(x.w, " and last chunk")
		return nil, err
	})
	rec := httptest.NewRecorder()
	go func() {
		defer close(done)
		handle(rec, httptest.NewRequest("GET", "/test", nil))
	}()
	<-entered
	state := a.prepareUpdate(t.Context())
	close(finish)
	<-done
	if state != "busy" || rec.Code != 200 || rec.Body.String() != "first chunk and last chunk" {
		t.Fatalf("interrupted response: %s (%d)", state, rec.Code)
	}
	if got := a.prepareUpdate(t.Context()); got != "ready" {
		t.Fatalf("after response: %s", got)
	}
}
