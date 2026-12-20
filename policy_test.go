package main

import (
	"errors"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/pquerna/otp/totp"
)

func TestPolicyIsolation(t *testing.T) {
	c := fixtureConfig(t)
	a := app{cfg: c}
	must(t, a.loadLang())
	open, restricted := defaults(c), defaults(c)
	restricted.Policies["request"] = Policy{Default: "email", Allowed: []string{"email"}, Days: 2, MaxDays: 5}
	v := func() Options {
		return Options{Title: "Art", Days: 3, Brand: open.Brand, Protection: "open", Language: "ca"}
	}
	opts := v()
	if !a.optionsValid("request", &opts, open) || a.optionsValid("request", &opts, restricted) {
		t.Fatal("policies shared")
	}
	opts.Protection = "email"
	if a.optionsValid("request", &opts, restricted) {
		t.Fatal("missing recipient")
	}
	opts.Emails = []string{"person@example.invalid"}
	if !a.optionsValid("request", &opts, restricted) {
		t.Fatal("allowed policy refused")
	}
	for _, d := range []int{-1, 0, 6, 3651} {
		opts.Days = d
		if a.optionsValid("request", &opts, restricted) {
			t.Errorf("accepted lifetime %d", d)
		}
	}
	test := v()
	test.Emails = []string{"a@example.invalid\r\nCc: b@example.invalid"}
	if a.optionsValid("request", &test, open) {
		t.Fatal("invalid address")
	}
	req := v()
	req.Protection = "open"
	req.Receipt = true
	if a.optionsValid("request", &req, open) {
		t.Fatal("automatic receipt to unverified recipient")
	}
}
func TestCatalogs(t *testing.T) {
	a := app{cfg: fixtureConfig(t)}
	must(t, a.loadLang())
	for _, raw := range []string{`{"x":"1","x":"2"}`, `{"x":0}`, `{"x":"a"}{}`, `[]`} {
		if readCatalog([]byte(raw), map[string]string{}) == nil {
			t.Errorf("accepted %s", raw)
		}
	}
	// PR simulation. A new locale must work for the picker, HTTP endpoint
	// and outgoing messages without a branch in the product.
	catalog := maps.Clone(a.langs["en"])
	catalog["_name"] = "English (UK)"
	catalog["test_subject"] = "A localised {brand} subject"
	a.langs["en-GB"] = catalog
	must(t, checkCatalogs(a.langs))
	w := httptest.NewRecorder()
	a.router(true).ServeHTTP(w, httptest.NewRequest("GET", a.cfg.PublicURL+"/i18n/en-GB", nil))
	if w.Code != 200 || !strings.Contains(w.Body.String(), catalog["_name"]) {
		t.Fatal("unknown locale")
	}
	m := a.render(Message{Language: "en-GB", Kind: "test", Brand: defaults(a.cfg).Brand})
	if m.Subject != "A localised SynoTransfer subject" {
		t.Fatal("locale ignored")
	}
	delete(catalog, "language")
	if checkCatalogs(a.langs) == nil {
		t.Fatal("missing key not detected")
	}
	catalog["language"] = "Language"
	catalog["fileCount_one"] = "{count} file"
	if checkCatalogs(a.langs) == nil {
		t.Fatal("changed variable ignored")
	}
	delete(a.langs, "en-GB")
	arabic := maps.Clone(a.langs["en"])
	a.langs["ar"] = arabic
	if checkCatalogs(a.langs) == nil {
		t.Fatal("missing plural forms")
	}
	for k := range a.langs["ca"] {
		if prefix, ok := strings.CutSuffix(k, "_one"); ok {
			for _, form := range []string{"zero", "two", "few", "many"} {
				arabic[prefix+"_"+form] = arabic[prefix+"_other"]
			}
		}
	}
	must(t, checkCatalogs(a.langs))
}
func TestBrandIsolationAndEscaping(t *testing.T) {
	a := app{cfg: fixtureConfig(t)}
	must(t, a.loadLang())
	general := defaults(a.cfg).Brand
	local := general
	local.Name = "Estudi de prova"
	local.Subject = "La sessió"
	local.Body = "<em>Exemple</em>"
	local.Accent = "#f3fb46"
	local.Background = "#824511"
	local.Font = "serif"
	local.Button = "Envia la mostra"
	m := Message{Language: "ca", Kind: "invite", Request: true, Brand: local, URL: "https://example.invalid", Title: "<script>alert(1)</script>"}
	result := a.render(m)
	if result.Subject != local.Subject || !strings.Contains(result.HTML, "&lt;em&gt;") || strings.Contains(result.HTML, "<script>") {
		t.Fatal("brand escape")
	}
	for _, fragment := range []string{"#f3fb46;color:#000000", "background-color:#824511", "Georgia,serif", local.Button} {
		if !strings.Contains(result.HTML, fragment) {
			t.Fatalf("missing email brand %q", fragment)
		}
	}
	if inkColor("#111111") != "#ffffff" || inkColor("#FFFFFF") != "#000000" || inkColor("#ff0000") != "#000000" {
		t.Fatal("unreadable foreground")
	}
	m.Brand = general
	expected := a.render(m)
	if strings.Contains(expected.HTML, local.Name) || expected.Subject == result.Subject || !strings.Contains(expected.Subject, general.Name) {
		t.Fatal("leaked brand")
	}
	local.Accent = "url(data:text/html,hi)"
	if local.valid() {
		t.Fatal("arbitrary CSS")
	}
}
func TestRange(t *testing.T) {
	for s, v := range map[string]interval{"": {0, 7, false}, "bytes=2-": {2, 5, true}, "bytes=1-3": {1, 3, true}, "bytes=-2": {5, 2, true}, "bytes=-31": {0, 7, true}, "bytes=3-9": {3, 4, true}} {
		r, e := byteRange(s, 7)
		must(t, e)
		if r != v {
			t.Errorf("%s = %v", s, r)
		}
	}
	for _, s := range []string{"items=1-7", "bytes=5-3", "bytes=-0", "bytes=7-", "bytes=2-3,4-6", "bytes=1-9223372036854775808", "bytes=--1", "bytes= 2-3"} {
		if _, e := byteRange(s, 7); asProblem(e).status != 416 {
			t.Errorf("accepted %s", s)
		}
	}
	if _, e := byteRange("bytes=0-", 0); e == nil {
		t.Fatal("range on empty file")
	}
}
func TestTwoOrigins(t *testing.T) {
	a := app{cfg: fixtureConfig(t)}
	must(t, a.loadLang())
	for _, tc := range []struct {
		public             bool
		path, host, method string
		status             int
	}{
		{true, "/api/admin", a.cfg.PublicURL, "GET", 404},
		{true, "/api/login", a.cfg.PublicURL, "POST", 403},
		{true, "/api/login", a.cfg.PublicURL, "GET", 404},
		{true, "/assets/panel.js", a.cfg.PublicURL, "GET", 404},
		{false, "/api/access", a.cfg.PanelURL, "GET", 404},
		{false, "/api/me", a.cfg.PanelURL, "GET", 401},
		{false, "/team/api/me", a.cfg.PanelURL, "GET", 404},
		{true, "/team/api/me", a.cfg.PublicURL, "GET", 404},
		{false, "/l/example", a.cfg.PanelURL, "GET", 404},
		{false, "/", a.cfg.PublicURL, "GET", 421},
		{true, "/", "http://other.invalid", "GET", 421},
	} {
		req := httptest.NewRequest(tc.method, tc.host+tc.path, nil)
		w := httptest.NewRecorder()
		a.router(tc.public).ServeHTTP(w, req)
		if w.Code != tc.status {
			t.Errorf("%s %s: %d", tc.method, tc.path, w.Code)
		}
		if !strings.Contains(w.Header().Get("Content-Security-Policy"), "frame-ancestors 'none'") || w.Header().Get("Referrer-Policy") != "no-referrer" || !strings.Contains(w.Header().Get("Cache-Control"), "no-store") {
			t.Fatal("incomplete security headers")
		}
	}
	x := testRequest(&a, t.Context(), "", obj{})
	x.cfg.PanelURL = "https://team.example.invalid"
	x.cookie("st_session", ticket(), "/api/", 100)
	c := x.w.(*httptest.ResponseRecorder).Result().Cookies()[0]
	if !c.HttpOnly || !c.Secure || c.SameSite != http.SameSiteStrictMode || c.Domain != "" {
		t.Fatal("unsafe cookie")
	}
}
func TestSingleDomain(t *testing.T) {
	c := fixtureConfig(t)
	c.PanelURL, c.PublicURL = "", "https://send.example.org"
	must(t, c.validate())
	if !c.singleDomain() || c.panelOrigin() != c.PublicURL {
		t.Fatal("expected a single origin for links and notifications")
	}
	a := app{cfg: c}
	must(t, a.loadLang())
	routes := a.router(false)
	for _, tc := range []struct {
		method, path, site string
		status             int
		want               string
	}{
		{"GET", "/", "", 200, "/assets/panel.js"},
		{"GET", "/l/example", "", 200, "/assets/public.js"},
		{"GET", "/api/admin", "", 404, ""},
		{"GET", "/api/me", "", 404, ""},
		{"GET", "/team/api/me", "", 401, "login_required"},
		{"GET", "/team/api/admin", "", 401, "login_required"},
		{"GET", "/team/api/me", "cross-site", 403, "origin"},
		{"GET", "/api/l/example/view", "cross-site", 403, "origin"},
		{"POST", "/team/api/login", "cross-site", 403, "origin"},
		{"POST", "/api/access", "cross-site", 403, "origin"},
		{"POST", "/api/login", "same-origin", 404, ""},
		{"POST", "/team/api/access", "same-origin", 404, ""},
		{"POST", "/team/api/login", "same-origin", 400, "invalid"},
	} {
		req := httptest.NewRequest(tc.method, c.PublicURL+tc.path, nil)
		req.Header.Set("Sec-Fetch-Site", tc.site)
		req.Header.Set("Origin", c.PublicURL)
		req.Header.Set("X-ST", "1")
		w := httptest.NewRecorder()
		routes.ServeHTTP(w, req)
		if w.Code != tc.status || !strings.Contains(w.Body.String(), tc.want) {
			t.Errorf("%s %s (%s): %d", tc.method, tc.path, tc.site, w.Code)
		}
	}
	for _, life := range []int{43200, -1} {
		x := testRequest(&a, t.Context(), "", obj{})
		x.setSession(ticket(), life)
		got := x.w.(*httptest.ResponseRecorder).Result().Cookies()[0]
		if got.Name != "st_team" || got.Path != "/team/api/" || got.MaxAge != life ||
			!got.HttpOnly || !got.Secure || got.SameSite != http.SameSiteStrictMode || got.Domain != "" {
			t.Fatal("unexpected dashboard session scope")
		}
	}
}
func TestOTP(t *testing.T) {
	const testKey = "JBSWY3DPEHPK3PXP"
	instant := time.Unix(1080000, 0)
	code, err := totp.GenerateCode(testKey, instant)
	must(t, err)
	n, ok := validateCode(testKey, code, instant.Add(30*time.Second))
	if !ok || n != instant.Unix()/30 {
		t.Fatal("did not match the original step")
	}
	if _, ok = validateCode(testKey, code, instant.Add(3*time.Minute)); ok {
		t.Fatal("expired code accepted")
	}
}
func TestConfig(t *testing.T) {
	c := fixtureConfig(t)
	must(t, c.validate())
	for _, edit := range []func(*Config){
		func(c *Config) { c.PanelURL = "http://panel.example.org" },
		func(c *Config) { c.Private = "0.0.0.0:8080"; c.PanelURL = "https://panel.example.org" },
		func(c *Config) { c.Staging = filepath.Join(c.SandboxDir, "private") },
		func(c *Config) { c.NAS.Service = "admin" },
		func(c *Config) { c.NAS.Inbox = "/Different" },
		func(c *Config) { c.SourceURL = "http://example.org" },
		func(c *Config) { c.PanelURL = "https://TEST.example.org"; c.PublicURL = "https://test.example.org:443" },
	} {
		copy := c
		edit(&copy)
		if copy.validate() == nil {
			t.Fatal("unsafe configuration")
		}
	}
	must(t, os.Mkdir(c.Staging, 0700))
	must(t, os.Chmod(c.Staging, 0755))
	_, e := initApp(t.Context(), c)
	if e == nil || e.Error() != "private_staging_directory_required" {
		t.Fatal("unsafe spool accepted")
	}
	fi, e := os.Stat(c.Staging)
	must(t, e)
	if fi.Mode().Perm() != 0755 {
		t.Fatal("changed permissions on existing storage")
	}
}
func TestSignedScopes(t *testing.T) {
	v, e := newVault(ticket())
	must(t, e)
	sealed := v.seal("grant:u", []byte("fixture"))
	data, e := v.open("grant:u", sealed)
	must(t, e)
	if string(data) != "fixture" {
		t.Fatal("grant does not round-trip")
	}
	if _, e = v.open("entry:u", sealed); e == nil {
		t.Fatal("wrong context accepted")
	}
	if _, e = newVault(""); e == nil || errors.Is(e, os.ErrNotExist) {
		t.Fatal("missing master key")
	}
}

func TestTrustedProxyClientAddress(t *testing.T) {
	a := app{cfg: fixtureConfig(t)}
	x := testRequest(&a, t.Context(), "", obj{})
	x.r.RemoteAddr = "127.0.0.1:8501"
	x.r.Header.Set("X-Forwarded-For", "192.0.2.3")
	x.r.Header.Set("X-Real-IP", "192.0.2.5")
	if x.ip() != "127.0.0.1" {
		t.Fatal("untrusted header was used")
	}
	a.cfg.TrustedProxies = []string{"127.0.0.1"}
	if x.ip() != "192.0.2.5" {
		t.Fatal("proxy address missing")
	}
	for _, bad := range []string{"192.0.2.10, 192.0.2.11", "spoofed", ""} {
		x.r.Header.Set("X-Real-IP", bad)
		if x.ip() != "127.0.0.1" {
			t.Fatal("accepted a list or invalid address")
		}
	}
	a.cfg.TrustedProxies = []string{"192.0.2.1"}
	if a.cfg.validate() == nil {
		t.Fatal("non-private last hop accepted")
	}
}
