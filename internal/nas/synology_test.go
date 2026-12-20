package nas

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
)

func TestPaths(t *testing.T) {
	for _, p := range []string{"", "/", "/team/..", "/team/../other", "/team//x", "/team/s/", "/team/A\u200d", "/team/#recycle", "/team/.snapshot", "/team/a\\b", "/team/\x00x", "/team/x.", "/team/\n", "/team/e\u0301", "/team/x:fork", "/team-old"} {
		if Inside(p, "/team") {
			t.Errorf("accepted %q", p)
		}
	}
	for _, p := range []string{"/team", "/team/Bústia", "/team/pèndol 1.png"} {
		if !Inside(p, "/team") {
			t.Errorf("rejected %q", p)
		}
	}
}
func TestPerFileError(t *testing.T) {
	for _, row := range []struct {
		body string
		want error
	}{
		{`{"success":true,"data":{"files":[{"path":"/team/a","code":408}]}}`, Missing},
		{`{"success":false,"error":{"code":407}}`, Denied},
		{`{"success":false,"error":{"code":119}}`, Expired},
		{`{"success":true,"data":{"files":[]}}`, Offline},
	} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method != "POST" || r.URL.RawQuery != "" || r.Header.Get("X-SYNO-TOKEN") != "csrftoken" {
				t.Error("wrong request")
			}
			w.Write([]byte(row.body))
		}))
		s := &Synology{endpoint: srv.URL, client: srv.Client(), roots: []string{"/team"}}
		_, err := s.Stat(context.Background(), Grant{ID: "sid", Token: "csrftoken"}, "/team/a")
		srv.Close()
		if !errors.Is(err, row.want) {
			t.Fatalf("got %v", err)
		}
	}
}
func TestReadOnlyBoundaries(t *testing.T) {
	s, err := NewSynology("example.org", "192.0.2.1", 5001, []string{"/team"})
	if err == nil || s != nil {
		t.Fatal("public address")
	}
	s, err = NewSynology("nas.example.org", "192.168.1.1", 5001, []string{"/team"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.Stat(context.Background(), Grant{}, "/outside"); !errors.Is(err, Denied) {
		t.Fatal(err)
	}
	if err = s.Put(context.Background(), Grant{}, "/team", "../bad.txt", strings.NewReader("x"), 1); !errors.Is(err, Denied) {
		t.Fatal(err)
	}
}

// The optional live probe accepts input from a private file descriptor only.
// It checks directory metadata and permission to create a new filename; it never creates files.
func TestAuthorizedLab(t *testing.T) {
	if os.Getenv("ST_LIVE_METADATA") != "1" {
		t.Skip("no private fixture")
	}
	var cfg struct {
		IP, Host, Root string
		Port           int
		Users          []struct {
			User, Password string
			Read, Write    []string
		}
		Names []string
	}
	if err := json.NewDecoder(os.Stdin).Decode(&cfg); err != nil {
		t.Fatal("fixture")
	}
	s, err := NewSynology(cfg.Host, cfg.IP, cfg.Port, []string{cfg.Root})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	for i, u := range cfg.Users {
		func() {
			g, e := s.Login(ctx, u.User, u.Password, "")
			if e != nil {
				t.Fatal("login", e)
			}
			defer s.Logout(ctx, g)
			list, _, e := s.List(ctx, g, cfg.Root, 0, 100)
			if e != nil {
				t.Fatal("list", e)
			}
			includes := func(names []string, n string) bool {
				for _, v := range names {
					if v == n {
						return true
					}
				}
				return false
			}
			for j, name := range cfg.Names {
				p := cfg.Root + "/" + name
				nd, e := s.Stat(ctx, g, p)
				read := includes(u.Read, name)
				visible := false
				for _, it := range list {
					if it.Path == p {
						visible = true
					}
				}
				if (e == nil) != read || visible != read || (read && (!nd.Dir || nd.Identity == "")) {
					t.Errorf("identity %d folder %d read=%v listed=%v err=%v", i, j, read, visible, e)
				}
				e = s.CanCreate(ctx, g, p, "ST-permission-check.txt")
				if (e == nil) != includes(u.Write, name) {
					t.Errorf("identity %d folder %d create=%v", i, j, e)
				}
			}
			t.Logf("identity %d checked %d destinations", i, len(cfg.Names))
		}()
	}
}

func TestValidateExistingSession(t *testing.T) {
	for _, tc := range []struct {
		response string
		want     error
	}{
		{`{"success":true,"data":{"is_manager":false}}`, nil},
		{`{"success":true,"data":{"is_manager":true}}`, Denied},
		{`{"success":true,"data":{}}`, Denied},
		{`{"success":false,"error":{"code":106}}`, Expired},
		{`{"success":false,"error":{"code":107}}`, Expired},
		{`{"success":false,"error":{"code":119}}`, Expired},
		{`unavailable`, Offline},
	} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method != "GET" || r.FormValue("api") != "SYNO.FileStation.Info" || r.FormValue("method") != "get" ||
				r.FormValue("version") != "2" || len(r.URL.Query()) != 3 || r.Header.Get("Cookie") != "id=personal" || r.Header.Get("X-SYNO-TOKEN") != "token" {
				t.Error("not an authenticated File Station info check")
			}
			w.Write([]byte(tc.response))
		}))
		s := &Synology{endpoint: server.URL, client: server.Client()}
		err := s.Validate(t.Context(), Grant{User: "editor", ID: "personal", Token: "token"})
		server.Close()
		if !errors.Is(err, tc.want) {
			t.Fatalf("expected %v, got %v", tc.want, err)
		}
	}
}

func TestDiscoverWritableShares(t *testing.T) {
	cases := []string{"/photos", "/images", "/photos", "/home", "/homes", "/Docker", "/Restricted", "/restricted", "/Restricted/More", "/bad/../path", "/@system", "/#recycle"}
	var entries []map[string]any
	for _, p := range cases {
		entries = append(entries, map[string]any{"name": p[1:], "path": p, "isdir": true})
	}
	var refused atomic.Bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.URL.RawQuery != "" || r.FormValue("method") != "list_share" || r.FormValue("onlywritable") != "true" || r.Header.Get("Cookie") != "id=service" {
			t.Error("wrong request")
		}
		if refused.Load() {
			w.Write([]byte(`{"success":false,"error":{"code":119}}`))
			return
		}
		json.NewEncoder(w).Encode(map[string]any{"success": true, "data": map[string]any{"shares": entries, "total": len(entries)}})
	}))
	defer server.Close()
	s := &Synology{endpoint: server.URL, client: server.Client(), roots: []string{"/Restricted/Inbox"}}
	ctx := t.Context()
	if s.allowed("/photos") {
		t.Fatal("discovery was not requested")
	}
	extra, err := s.WritableShares(ctx, Grant{ID: "service"})
	if err != nil || strings.Join(extra, ",") != "/photos,/images" || !s.allowed("/photos/a") || s.allowed("/Restricted/More") {
		t.Fatalf("unexpected shares: %v %v", extra, err)
	}
	refused.Store(true)
	_, err = s.WritableShares(ctx, Grant{ID: "service"})
	if !errors.Is(err, Expired) || s.allowed("/photos/a") || !s.allowed("/Restricted/Inbox") {
		t.Fatal("kept stale scope or lost explicit root")
	}
}
