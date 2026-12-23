package main

import (
	"context"
	"database/sql"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"synotransfer/internal/nas"
)

//go:embed web/* locales/*/*.json LICENSE
var assets embed.FS

type obj = map[string]any
type problem struct {
	status int
	code   string
}

func (p problem) Error() string    { return p.code }
func fail(s int, key string) error { return problem{s, key} }

var invalid = problem{400, "invalid"}
var forbidden = problem{403, "denied"}
var gone = problem{410, "unavailable"}
var unauthorized = problem{401, "login_required"}
var notFound = problem{404, "not_found"}

func asProblem(e error) problem {
	var p problem
	if errors.As(e, &p) {
		return p
	}
	switch {
	case errors.Is(e, sql.ErrNoRows), errors.Is(e, nas.Missing):
		return notFound
	case errors.Is(e, nas.Denied):
		return forbidden
	case errors.Is(e, nas.OTP):
		return problem{401, "nas_otp"}
	case errors.Is(e, nas.Expired):
		return problem{409, "grant_expired"}
	case errors.Is(e, nas.Conflict):
		return problem{409, "conflict"}
	case errors.Is(e, nas.Invalid):
		return problem{400, "bad_name"}
	case errors.Is(e, nas.Changed):
		return problem{409, "changed"}
	case errors.Is(e, nas.Offline), errors.Is(e, context.DeadlineExceeded):
		return problem{503, "offline"}
	}
	return problem{500, "internal"}
}

type request struct {
	context.Context
	*app
	r       *http.Request
	w       http.ResponseWriter
	user    string
	admin   bool
	sid     string
	public  bool
	visitor string
	email   string
	link    Link
}

// Only a signed-in member or an admitted visitor may send a long list.
func (x *request) read(dst any) error { return x.decode(dst, 4<<20, 2*time.Minute) }

// Bodies are buffered before any credential is checked. Keep them small and
// brief so unauthenticated connections cannot accumulate memory.
func (x *request) readSmall(dst any) error { return x.decode(dst, 16<<10, 15*time.Second) }
func (x *request) decode(dst any, limit int64, patience time.Duration) error {
	if !strings.HasPrefix(x.r.Header.Get("Content-Type"), "application/json") {
		return invalid
	}
	// The server clears this deadline once the whole body has been read.
	_ = http.NewResponseController(x.w).SetReadDeadline(time.Now().Add(patience))
	d := json.NewDecoder(http.MaxBytesReader(x.w, x.r.Body, limit))
	d.DisallowUnknownFields()
	if e := d.Decode(dst); e != nil {
		return invalid
	}
	if d.Decode(new(any)) != io.EOF {
		return invalid
	}
	return nil
}
func (x *request) id() string { return x.r.PathValue("id") }
func (x *request) ip() string {
	raw, _, _ := net.SplitHostPort(x.r.RemoteAddr)
	ip := net.ParseIP(raw)
	// Only the configured last hop may supply a single rewritten client address.
	if ip != nil {
		for _, proxy := range x.cfg.TrustedProxies {
			if ip.Equal(net.ParseIP(proxy)) {
				if peer := net.ParseIP(x.r.Header.Get("X-Real-IP")); peer != nil {
					return peer.String()
				}
				return ip.String()
			}
		}
		if x.r.Header.Get("X-Real-IP") != "" && (ip.IsPrivate() || ip.IsLoopback()) {
			x.proxyNotice.Do(func() {
				log.Printf("untrusted_proxy peer=%s clients share their limits until it is listed in trustedProxies", ip)
			})
		}
		return ip.String()
	}
	return raw
}
func (x *request) cookie(name, value, path string, life int) {
	secure := strings.HasPrefix(x.cfg.panelOrigin(), "https:")
	if x.public {
		secure = strings.HasPrefix(x.cfg.PublicURL, "https:")
	}
	http.SetCookie(x.w, &http.Cookie{Name: name, Value: value, Path: path, HttpOnly: true, Secure: secure, SameSite: http.SameSiteStrictMode, MaxAge: life})
}
func reply(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if status != 204 {
		_ = json.NewEncoder(w).Encode(v)
	}
}

type handler func(*request) (any, error)
type role int

const (
	guest role = iota
	staff
	admin
	visitor
	receipt
)

func (a *app) endpoint(pub bool, access role, h handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !a.updates.begin() {
			w.Header().Set("Retry-After", "3")
			reply(w, http.StatusServiceUnavailable, obj{"error": "busy"})
			return
		}
		defer a.updates.end()
		x := &request{Context: r.Context(), app: a, r: r, w: w, public: pub}
		var e error
		if access == staff || access == admin {
			e = x.authenticate()
			if e == nil && access == admin && !x.admin {
				e = forbidden
			}
		} else if access == visitor || access == receipt {
			e = x.authorize(access == receipt)
		}
		var result any
		if e == nil {
			result, e = h(x)
		}
		if e != nil {
			p := asProblem(e)
			if p.status == 500 {
				log.Printf("request failed route=%q class=%T", r.Pattern, e)
			}
			if p.status == 429 {
				w.Header().Set("Retry-After", "3")
			}
			if r.Method == http.MethodHead {
				w.Header().Set("X-ST-Error", p.code)
			}
			reply(w, p.status, obj{"error": p.code})
			return
		}
		if result != nil {
			reply(w, 200, result)
		}
	}
}
func (a *app) registerAPI(mux *http.ServeMux, public bool) {
	add := func(pattern string, access role, h handler) { mux.HandleFunc(pattern, a.endpoint(public, access, h)) }
	add("GET /api/bootstrap", guest, bootstrap)
	add("GET /api/media/{media}", guest, getImage)
	if !public {
		add("POST /api/login", guest, login)
		add("POST /api/enroll", guest, enroll)
		add("POST /api/factor", guest, factor)
		add("POST /api/logout", staff, logout)
		add("GET /api/me", staff, me)
		add("GET /api/sessions", staff, sessions)
		add("POST /api/sessions/{sid}", staff, killSession)
		add("POST /api/disconnect", staff, disconnect)
		add("POST /api/preferences", staff, preferences)
		add("GET /api/nas", staff, browse)
		add("GET /api/links", staff, links)
		add("POST /api/links", staff, createLink)
		add("GET /api/links/{id}", staff, linkDetails)
		add("POST /api/links/{id}/manage", staff, manageLink)
		add("GET /api/links/{id}/changes", staff, reviewChanges)
		add("POST /api/links/{id}/approve", staff, approveChanges)
		add("POST /api/links/{id}/batches", staff, createBatch)
		add("GET /api/links/{id}/files", staff, filesList)
		add("GET /api/links/{id}/batches/{batch}/download/{file}", staff, receivedDownload)
		add("GET /api/events", staff, events)
		add("POST /api/media", staff, putImage)
		add("GET /api/admin", admin, adminInfo)
		add("POST /api/admin", admin, updateAdmin)
		add("POST /api/admin/enroll", admin, createEnrollment)
		add("POST /api/admin/resolve/{file}", admin, resolve)
		add("POST /api/admin/mail", admin, testMail)
		add("GET /api/admin/mail/{mail}", admin, mailPreview)
		add("GET /api/admin/metrics", admin, metrics)
	} else {
		add("POST /api/access", guest, accessLink)
		add("GET /api/l/{id}/view", visitor, viewLink)
		add("POST /api/l/{id}/batches", visitor, createBatch)
		add("GET /api/l/{id}/files", receipt, filesList)
		add("GET /api/l/{id}/download/{file}", visitor, download)
	}
	prefix := "/api/links/{id}/uploads/{file}"
	level := staff
	if public {
		prefix = "/api/l/{id}/uploads/{file}"
		level = visitor
	}
	add("HEAD "+prefix, level, headUpload)
	add("PATCH "+prefix, level, patchUpload)
	add("GET "+prefix+"/prefix", level, chunkPrefix)
	add("POST "+prefix+"/proof", level, bindUpload)
	add("POST "+prefix+"/action", level, uploadAction)
}

func (a *app) router(public bool) http.Handler {
	mux := http.NewServeMux()
	shared := a.cfg.singleDomain() && !public
	if shared {
		// The panel and the link pages share a host, but not a cookie path
		// or an API handler. Keep unauthenticated link requests on /api/.
		team := http.NewServeMux()
		a.registerAPI(team, false)
		mux.Handle("/team/api/", http.StripPrefix("/team", team))
		a.registerAPI(mux, true)
	} else {
		a.registerAPI(mux, public)
	}
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if a.db.PingContext(ctx) != nil {
			w.WriteHeader(503)
			return
		}
		reply(w, 200, obj{"ok": true})
	})
	mux.HandleFunc("GET /license", func(w http.ResponseWriter, r *http.Request) { serveAsset(w, "LICENSE", "text/plain") })
	mux.HandleFunc("GET /source", func(w http.ResponseWriter, r *http.Request) {
		if a.cfg.SourceURL != "" {
			http.Redirect(w, r, a.cfg.SourceURL, 302)
			return
		}
		source, e := os.Open("synotransfer-source.tar.gz")
		if e != nil {
			http.NotFound(w, r)
			return
		}
		defer source.Close()
		w.Header().Set("Content-Type", "application/gzip")
		w.Header().Set("Content-Disposition", "attachment; filename=synotransfer-source.tar.gz")
		io.Copy(w, source)
	})
	mux.HandleFunc("GET /i18n/{lang}", func(w http.ResponseWriter, r *http.Request) {
		lang := r.PathValue("lang")
		if !a.hasLang(lang) {
			http.NotFound(w, r)
			return
		}
		reply(w, 200, a.langs[lang])
	})
	mux.HandleFunc("GET /assets/{asset}", func(w http.ResponseWriter, r *http.Request) {
		file := r.PathValue("asset")
		if !fs.ValidPath(file) || strings.Contains(file, "/") || public && (file == "admin.js" || file == "panel.js") {
			http.NotFound(w, r)
			return
		}
		typ := "text/javascript"
		switch {
		case strings.HasSuffix(file, ".css"):
			typ = "text/css"
		case strings.HasSuffix(file, ".svg"):
			typ = "image/svg+xml"
		case strings.HasSuffix(file, ".woff2"):
			typ = "font/woff2"
		case !strings.HasSuffix(file, ".js"):
			http.NotFound(w, r)
			return
		}
		serveAsset(w, "web/"+file, typ)
	})
	panelPage := func(w http.ResponseWriter, r *http.Request) { serveAsset(w, "web/panel.html", "text/html") }
	linkPage := func(w http.ResponseWriter, r *http.Request) { serveAsset(w, "web/public.html", "text/html") }
	if public {
		mux.HandleFunc("GET /{$}", linkPage)
	} else {
		mux.HandleFunc("GET /{$}", panelPage)
	}
	if public || shared {
		mux.HandleFunc("GET /l/{id}", linkPage)
	}
	base := a.cfg.panelOrigin()
	if public {
		base = a.cfg.PublicURL
	}
	target, _ := url.Parse(base)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w = a.steady(w)
		defer func() {
			if v := recover(); v != nil {
				if v != http.ErrAbortHandler {
					log.Printf("request panic route=%q class=%T", r.Pattern, v)
				}
				panic(http.ErrAbortHandler)
			}
		}()
		h := w.Header()
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Cache-Control", "private, no-store")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("X-Robots-Tag", "noindex, nofollow, noarchive")
		h.Set("Cross-Origin-Resource-Policy", "same-origin")
		h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=(), payment=()")
		h.Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self' 'unsafe-inline'; font-src 'self'; img-src 'self' data: blob:; connect-src 'self'; form-action 'self'; base-uri 'none'; object-src 'none'; frame-ancestors 'none'; worker-src 'self'; media-src 'self' blob:")
		if target.Scheme == "https" {
			h.Set("Strict-Transport-Security", "max-age=31536000")
		}
		if r.Host != target.Host && r.URL.Path != "/healthz" {
			reply(w, 421, obj{"error": "host"})
			return
		}
		if r.Method != "GET" && r.Method != "HEAD" {
			if r.Header.Get("Origin") != base || r.Header.Get("X-ST") != "1" || r.Header.Get("Sec-Fetch-Site") == "cross-site" {
				reply(w, 403, obj{"error": "origin"})
				return
			}
		}
		if (strings.HasPrefix(r.URL.Path, "/api/") || strings.HasPrefix(r.URL.Path, "/team/api/")) && r.Header.Get("Sec-Fetch-Site") == "cross-site" {
			reply(w, 403, obj{"error": "origin"})
			return
		}
		mux.ServeHTTP(w, r)
	})
}
func serveAsset(w http.ResponseWriter, name, typ string) {
	b, e := assets.ReadFile(name)
	if os.Getenv("ST_DEV_WEB") == "1" && strings.HasPrefix(name, "web/") && fs.ValidPath(name) {
		b, e = os.ReadFile(name)
	}
	if e != nil {
		w.WriteHeader(404)
		return
	}
	w.Header().Set("Content-Type", typ)
	w.Header().Set("Content-Length", fmt.Sprint(len(b)))
	w.Write(b)
}
