package main

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"image"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"synotransfer/internal/nas"
)

func must(t testing.TB, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func secretFile(t testing.TB, path, value string) string {
	t.Helper()
	must(t, os.WriteFile(path, []byte(value), 0600))
	return path
}

func fixtureConfig(t testing.TB) Config {
	t.Helper()
	dir := t.TempDir()
	c := Config{
		Mode: "sandbox", Private: "127.0.0.1:8080", Public: "127.0.0.1:8081",
		PanelURL: "http://127.0.0.1:8080", PublicURL: "http://127.0.0.1:8081",
		Staging: filepath.Join(dir, "spool"), SandboxDir: filepath.Join(dir, "storage"),
		MasterKeyFile: secretFile(t, filepath.Join(dir, "key"), ticket()), DatabaseFile: filepath.Join(dir, "db"),
		Capacity: 32 << 20, MinFree: 16 << 20, Simultaneous: 3, Workers: 2, GrantHours: 6,
		Team: map[string]TeamMember{}, SandboxACL: map[string]map[string]string{},
	}
	c.NAS.Service = "service"
	c.NAS.Inbox = "/Studio/Inbox"
	c.NAS.Roots = []string{"/Studio"}
	for _, name := range []string{"editor", "admin", "reader", "service", "other"} {
		if name != "service" {
			c.Team[name] = TeamMember{Admin: name == "admin" || name == "other", Publish: true, Email: name + "@example.invalid"}
		}
		c.SandboxACL[name] = map[string]string{"/Studio": "rw"}
	}
	c.SandboxACL["reader"]["/Studio"] = "r"
	c.SandboxACL["other"]["/Studio/Project"] = "r"
	c.Mail.From = "service@example.invalid"
	for _, path := range []string{"/Studio/Project", c.NAS.Inbox, "/Studio/Originals"} {
		must(t, os.MkdirAll(filepath.Join(c.SandboxDir, path), 0700))
	}
	return c
}

// Each integration test uses its own temporary namespace. Refuse all
// databases except names explicitly ending in _test. No fixture uses DSM.
func integration(t testing.TB) *app {
	t.Helper()
	dsn := os.Getenv("ST_TEST_DSN")
	if dsn == "" {
		t.Skip("ST_TEST_DSN is unset")
	}
	if strings.Contains(dsn, "://") {
		t.Fatal("ST_TEST_DSN must use libpq keyword syntax")
	}
	db, err := sql.Open("postgres", dsn)
	must(t, err)
	t.Cleanup(func() { db.Close() })
	var name string
	must(t, db.QueryRow("SELECT current_database()").Scan(&name))
	if !strings.HasSuffix(name, "_test") {
		t.Fatal("dedicated database ending in _test required")
	}
	schema := "case_" + id()
	_, err = db.Exec("CREATE SCHEMA " + schema)
	must(t, err)
	t.Cleanup(func() {
		_, e := db.Exec("DROP SCHEMA " + schema + " CASCADE")
		if e != nil {
			t.Error(e)
		}
	})
	c := fixtureConfig(t)
	secretFile(t, c.DatabaseFile, dsn+" search_path="+schema)
	a, e := initApp(t.Context(), c)
	must(t, e)
	t.Cleanup(a.close)
	for u := range c.Team {
		g := nas.Grant{User: u, ID: id()}
		box := a.vault.seal("grant:"+u, []byte(toJSON(g)))
		execSQL(t, a, "UPDATE members SET grant_box=$1,valid_until=now()+interval '1 hour' WHERE name=$2", box, u)
	}
	return a
}
func execSQL(t testing.TB, a *app, q string, args ...any) {
	t.Helper()
	_, e := a.db.ExecContext(t.Context(), q, args...)
	must(t, e)
}
func countRows(t testing.TB, a *app, q string, args ...any) int {
	t.Helper()
	var n int
	must(t, a.db.QueryRowContext(t.Context(), q, args...).Scan(&n))
	return n
}
func testRequest(a *app, ctx context.Context, user string, body any) *request {
	req := httptest.NewRequestWithContext(ctx, "POST", "/test", strings.NewReader(toJSON(body)))
	req.Header.Set("Content-Type", "application/json")
	m, _ := a.member(user)
	return &request{Context: ctx, app: a, user: user, admin: m.Admin, r: req, w: httptest.NewRecorder()}
}
func createFixture(t testing.TB, a *app) (Link, string) {
	t.Helper()
	s, rev, err := a.settings(t.Context())
	must(t, err)
	v, e := createLink(testRequest(a, t.Context(), "editor", linkInput{
		Kind: "request", Options: Options{Title: "Materials", Brand: s.Brand, Protection: "open", Days: 7, Language: "ca", Destination: "/Studio/Project", Notify: true},
		SettingsRevision: rev,
	}))
	must(t, e)
	l := v.(Link)
	guest := sha(ticket())
	execSQL(t, a, `INSERT INTO visitors(id,link,revision,expires) VALUES($1,$2,1,now()+interval '1 day')`, guest, l.ID)
	return l, guest
}
func stage(t testing.TB, a *app, l Link, guest, name, data string) File {
	t.Helper()
	return stageBatch(t, a, l, guest, map[string]string{name: data})[0]
}
func stageBatch(t testing.TB, a *app, l Link, guest string, contents map[string]string) []File {
	t.Helper()
	in := batchInput{Key: id()}
	for name, data := range contents {
		in.Files = append(in.Files, fileInput{Name: name, Size: int64(len(data)), Fingerprint: sha(data)})
	}
	x := testRequest(a, t.Context(), "", in)
	x.public = l.Kind == "request"
	if x.public {
		x.visitor = guest
	} else {
		x.user = l.Owner
	}
	x.link = l
	x.r.SetPathValue("id", l.ID)
	v, e := createBatch(x)
	must(t, e)
	files := v.(obj)["files"].([]File)
	for i, f := range files {
		data := contents[f.Name]
		if data != "" {
			s, err := a.spool.OpenFile(f.ID, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0600)
			must(t, err)
			_, err = s.WriteString(data)
			must(t, err)
			must(t, s.Close())
			for start := 0; start < len(data); start += int(chunkSize) {
				block := data[start:min(len(data), start+int(chunkSize))]
				execSQL(t, a, "INSERT INTO chunks(file,pos,n,digest) VALUES($1,$2,$3,$4)", f.ID, start, len(block), sha(block))
			}
			execSQL(t, a, "UPDATE files SET state='verifying',position=size,reserved=true WHERE id=$1", f.ID)
		}
		files[i] = reload(t, a, f)
	}
	return files
}
func reload(t testing.TB, a *app, f File) File {
	t.Helper()
	v, e := scanFile(a.db.QueryRow("SELECT "+fileColumns+" FROM files WHERE id=$1", f.ID))
	must(t, e)
	return v
}
func processOne(t testing.TB, a *app, expected string) File {
	t.Helper()
	f, e := a.claim(t.Context())
	must(t, e)
	a.process(t.Context(), &f)
	f = reload(t, a, f)
	if f.State != expected {
		t.Fatalf("expected %s, got %s (%s)", expected, f.State, f.Reason)
	}
	return f
}
func approve(t testing.TB, a *app, f File, user, action string) error {
	t.Helper()
	x := testRequest(a, t.Context(), user, obj{"action": action})
	x.r.SetPathValue("file", f.ID)
	_, e := resolve(x)
	return e
}
func TestMigrationAndInstallation(t *testing.T) {
	a := integration(t)
	must(t, migrate(t.Context(), a.db, a.cfg, a.vault))
	alien, _ := newVault(ticket())
	if migrate(t.Context(), a.db, a.cfg, alien) == nil {
		t.Fatal("unrelated encryption key accepted")
	}
	must(t, a.singleInstance(t.Context()))
	other := &app{db: a.db}
	if other.singleInstance(t.Context()) == nil {
		t.Fatal("second owner accepted")
	}
	execSQL(t, a, "INSERT INTO migrations(name,digest) VALUES('migrations/999_future.sql','unknown')")
	if err := migrate(t.Context(), a.db, a.cfg, a.vault); err == nil || err.Error() != "incompatible_schema" {
		t.Fatal("future schema accepted", err)
	}
	execSQL(t, a, "DELETE FROM migrations WHERE name='migrations/999_future.sql'")
	execSQL(t, a, "UPDATE migrations SET digest='changed' WHERE name='migrations/001_core.sql'")
	if migrate(t.Context(), a.db, a.cfg, a.vault) == nil {
		t.Fatal("modified migration not detected")
	}
}
func TestCapacityReservation(t *testing.T) {
	a := integration(t)
	attempt := func(n int64) error {
		return transact(t.Context(), a.db, func(tx *sql.Tx) error { return a.reserve(t.Context(), tx, n) })
	}
	must(t, attempt(10))
	if asProblem(attempt(a.cfg.Capacity+1)).status != 507 {
		t.Fatal("reservation exceeds capacity")
	}
	a.cfg.MinFree = diskFree(a.cfg.Staging) + 1
	if asProblem(attempt(10)).status != 507 {
		t.Fatal("minimum disk reserve ignored")
	}
}
func TestReadOnlyAccount(t *testing.T) {
	a := integration(t)
	info, e := me(testRequest(a, t.Context(), "reader", obj{}))
	must(t, e)
	s := info.(obj)["settings"].(Settings)
	if s.Inbox != "" || len(s.Roots) != 0 || len(s.Receive) != 0 {
		t.Fatal("private paths visible")
	}
	if _, _, e := a.canReceive(t.Context(), "reader", "/Studio/Project", ""); !errors.Is(e, nas.Denied) {
		t.Fatalf("unexpected access %v", e)
	}
}

func TestProgressiveReservation(t *testing.T) {
	a := integration(t)
	installSettings(t, a, func(s *Settings) { s.MaxBatch = 4 * a.cfg.Capacity })
	link, who := createFixture(t, a)
	task := func(input any, fid string) *request {
		x := testRequest(a, t.Context(), "", input)
		x.public, x.visitor, x.link = true, who, link
		x.r.SetPathValue("id", link.ID)
		x.r.SetPathValue("file", fid)
		return x
	}
	file := func(name string) fileInput {
		return fileInput{Name: name, Size: a.cfg.Capacity, Fingerprint: "blocks:" + sha(name)}
	}
	input := batchInput{Key: id(), Files: []fileInput{file("one"), file("two"), file("three")}}
	v, err := createBatch(task(input, ""))
	must(t, err)
	files := v.(obj)["files"].([]File)
	if len(files) != 3 || countRows(t, a, "SELECT count(*) FROM files WHERE reserved") != 0 {
		t.Fatal("unstarted jobs use disk")
	}
	bind := func(f File) error {
		_, e := bindUpload(task(obj{"proof": sha(f.Name)}, f.ID))
		return e
	}
	// Three simultaneous attempts. Exactly one can fit, even on different connections.
	ch := make(chan error, len(files))
	for _, f := range files {
		go func() { ch <- bind(f) }()
	}
	ok := 0
	for range files {
		e := <-ch
		if e == nil {
			ok++
		} else if asProblem(e).status != 507 {
			t.Fatal(e)
		}
	}
	if ok != 1 {
		t.Fatalf("%d accepted", ok)
	}
	var winner, other File
	for _, f := range files {
		if reload(t, a, f).Reserved {
			winner = f
		} else {
			other = f
		}
	}
	must(t, bind(winner))
	execSQL(t, a, "UPDATE files SET changed=now()-interval '31 minutes' WHERE id=$1", winner.ID)
	must(t, a.cleanup(t.Context()))
	must(t, bind(other))
	must(t, bind(other))
	if reload(t, a, winner).Reserved || !reload(t, a, other).Reserved {
		t.Fatal("idle reservation was not released")
	}
	execSQL(t, a, "UPDATE files SET position=1,changed=now()-interval '31 minutes' WHERE id=$1", other.ID)
	must(t, a.cleanup(t.Context()))
	if !reload(t, a, other).Reserved {
		t.Fatal("partial file lost its reservation")
	}
	execSQL(t, a, "UPDATE files SET state='cancelled' WHERE id=$1", other.ID)
	must(t, a.purge(t.Context(), other.ID))
	must(t, bind(winner))
}
func TestKeepCompleteOfflineDelivery(t *testing.T) {
	a := integration(t)
	l, guest := createFixture(t, a)
	f := stage(t, a, l, guest, "one.bin", "keep this")
	execSQL(t, a, "UPDATE files SET state='error',reason='offline' WHERE id=$1", f.ID)
	execSQL(t, a, "UPDATE links SET state='revoked' WHERE id=$1", l.ID)
	must(t, a.cleanup(t.Context()))
	f = reload(t, a, f)
	if f.State != "pending" || f.Purged || f.Attempted {
		t.Fatal("a completed upload was lost on revocation")
	}
	must(t, approve(t, a, f, "admin", "approve"))
	processOne(t, a, "saved")
}

func TestRestrictedNotifications(t *testing.T) {
	a := integration(t)
	ctx := t.Context()
	l, visitor := createFixture(t, a)
	l.Opt.Brand.Name = "Confidential brand"
	l.Opt.Brand.Button = "Private action"
	execSQL(t, a, "UPDATE links SET options=$1 WHERE id=$2", toJSON(l.Opt), l.ID)
	execSQL(t, a, "UPDATE members SET language='en' WHERE name='other'")
	stage(t, a, l, visitor, "private/contract.pdf", "fixture")
	a.cfg.SandboxACL["editor"][l.Opt.Destination] = "r"
	f := processOne(t, a, "pending")
	a.fileNotice(ctx, f)
	must(t, a.warn(ctx, f))
	// Two restricted admin alerts, two warnings and the owner's batch summary.
	if countRows(t, a, "SELECT count(*) FROM outbox") != 5 {
		t.Fatal("missing or duplicate notices")
	}
	var delivered int
	a.sendMail = func(_ context.Context, provider string, m Message) (string, error) {
		if m.To != "other@example.invalid" {
			return "", nil
		}
		if provider != "capture" || m.Language != "en" || m.Kind != "pending" && m.Kind != "warning" {
			t.Fatal("wrong language or provider")
		}
		view := a.render(m)
		for _, text := range []string{view.Text, view.HTML} {
			if !strings.Contains(text, "/#admin/pendingFiles") || !strings.Contains(text, "pending") {
				t.Fatal("missing link or translation")
			}
			for _, s := range []string{l.Opt.Title, l.ID, l.Opt.Destination, l.Opt.Brand.Name, l.Opt.Brand.Button, f.Name, "{title}"} {
				if strings.Contains(text, s) {
					t.Fatal("private data or untranslated field in generic notice")
				}
			}
		}
		delivered++
		return "", nil
	}
	for i := 0; i < 5; i++ {
		must(t, a.sendOne(ctx))
	}
	if delivered != 2 {
		t.Fatal("both notices must reach the administrator")
	}
	x := testRequest(a, ctx, "other", nil)
	info, err := adminInfo(x)
	must(t, err)
	if len(info.(obj)["pendingLinks"].(map[string]obj)) != 0 || info.(obj)["restricted"].(int) != 1 {
		t.Fatal("destination metadata visible to a restricted administrator")
	}
	authorized, err := adminInfo(testRequest(a, ctx, "admin", nil))
	must(t, err)
	details := authorized.(obj)["pendingLinks"].(map[string]obj)[l.ID]
	if details["destination"] != l.Opt.Destination || details["title"] != l.Opt.Title {
		t.Fatal("destination unavailable for review")
	}
	for _, row := range info.(obj)["mail"].([]obj) {
		if row["preview"] != false {
			t.Fatal("preview exposed another member's mail")
		}
		x.r.SetPathValue("mail", row["id"].(string))
		if _, e := mailPreview(x); !errors.Is(e, notFound) {
			t.Fatal("direct preview exposed another member's mail")
		}
	}
	logs, err := events(x)
	must(t, err)
	if strings.Contains(toJSON(logs), l.Opt.Title) {
		t.Fatal("activity log leaked the private title")
	}
}
func TestMediaVisibilityAndReplacement(t *testing.T) {
	a := integration(t)
	ctx := t.Context()
	var data bytes.Buffer
	must(t, png.Encode(&data, image.NewRGBA(image.Rect(0, 0, 3, 2))))
	upload := func() (any, error) {
		x := testRequest(a, ctx, "admin", nil)
		x.r.Body = io.NopCloser(bytes.NewReader(data.Bytes()))
		return putImage(x)
	}
	a.mediaSlots <- struct{}{}
	if _, err := upload(); asProblem(err).status != 429 {
		t.Fatal("image concurrency guard")
	}
	<-a.mediaSlots
	res, err := upload()
	must(t, err)
	key := res.(obj)["id"].(string)
	publicVisible := func() bool {
		x := testRequest(a, ctx, "", nil)
		x.r.SetPathValue("media", key)
		x.public = true
		_, e := getImage(x)
		return e == nil
	}
	if publicVisible() {
		t.Fatal("unpublished image visible")
	}
	installSettings(t, a, func(s *Settings) { s.Brand.Logo = key })
	if !publicVisible() {
		t.Fatal("missing default logo")
	}
	l, _ := createFixture(t, a)
	installSettings(t, a, func(s *Settings) { s.Brand.Logo = "" })
	s, _, err := a.settings(ctx)
	must(t, err)
	if !publicVisible() || !a.canUseBrand(ctx, l.Opt.Brand, s.Brand, "editor") || a.canUseBrand(ctx, l.Opt.Brand, s.Brand, "reader") {
		t.Fatal("owned logo did not follow link ownership")
	}
	execSQL(t, a, "UPDATE links SET state='revoked' WHERE id=$1", l.ID)
	if publicVisible() {
		t.Fatal("revoked logo visible")
	}
}

func TestLiveProgressDoesNotExtendSession(t *testing.T) {
	a := integration(t)
	ctx := t.Context()
	l, visitor := createFixture(t, a)
	cookie := ticket()
	execSQL(t, a, "INSERT INTO sessions(id,name,seen,expires) VALUES($1,'editor',now()-interval '30 minutes',now()+interval '1 hour')", sha(cookie))
	req := testRequest(a, ctx, "", nil)
	req.r.Method = "GET"
	req.r.SetPathValue("id", l.ID)
	req.r.AddCookie(&http.Cookie{Name: sessionCookie, Value: cookie})
	req.r.Header.Set("X-ST-Background", "1")
	must(t, req.authenticate())
	view, e := linkDetails(req)
	must(t, e)
	prev := view.(obj)["watch"].(string)
	if prev == "" {
		t.Fatal("missing progress identifier")
	}
	req.r.URL.RawQuery = "watch=" + prev
	view, e = linkDetails(req)
	must(t, e)
	if view.(obj)["unchanged"] != true || len(view.(obj)) != 1 {
		t.Fatal("watch repeated unchanged data")
	}
	stage(t, a, l, visitor, "example.txt", "sample")
	view, e = linkDetails(req)
	must(t, e)
	if view.(obj)["watch"] == prev || len(view.(obj)["files"].([]File)) != 1 {
		t.Fatal("not updated")
	}
	if countRows(t, a, "SELECT count(*) FROM sessions WHERE seen<now()-interval '25 minutes'") != 1 {
		t.Fatal("poll extended idle time")
	}
	req.r.Header.Del("X-ST-Background")
	must(t, req.authenticate())
	if countRows(t, a, "SELECT count(*) FROM sessions WHERE seen>now()-interval '1 minute'") != 1 {
		t.Fatal("interactive refresh did not extend session")
	}
	req.user = "other"
	req.admin = true
	if _, err := linkDetails(req); !errors.Is(err, notFound) {
		t.Fatal("poll identifier exposed a private request")
	}
}

func TestSharedInboxDelegatesOnlyExactInbox(t *testing.T) {
	a := integration(t)
	ctx := t.Context()
	a.cfg.NAS.SharedInbox = true
	s, rev, e := a.settings(ctx)
	must(t, e)
	info, e := me(testRequest(a, ctx, "reader", obj{}))
	must(t, e)
	if info.(obj)["settings"].(Settings).Inbox != s.Inbox {
		t.Fatal("reader cannot use the shared inbox")
	}
	input := linkInput{Kind: "request", Options: Options{Title: "Inbox", Brand: s.Brand, Protection: "open", Days: 7, Language: "ca"}, SettingsRevision: rev}
	v, e := createLink(testRequest(a, ctx, "reader", input))
	must(t, e)
	l := v.(Link)
	if l.Opt.Destination != s.Inbox || l.Opt.DestinationID == "" {
		t.Fatal("missing destination binding")
	}
	guest := sha(ticket())
	execSQL(t, a, `INSERT INTO visitors(id,link,revision,expires) VALUES($1,$2,1,now()+interval '1 day')`, guest, l.ID)
	stage(t, a, l, guest, "nested/media.bin", "hello")
	f := processOne(t, a, "saved")
	content, e := os.ReadFile(filepath.Join(a.cfg.SandboxDir, f.Destination))
	must(t, e)
	if string(content) != "hello" || !f.Purged || !strings.HasPrefix(f.Destination, s.Inbox+"/ST-") {
		t.Fatal("wrong delivery")
	}
	for _, p := range []string{"/Studio/Project", filepath.Dir(f.Destination), s.Inbox + "/ST-" + f.Batch} {
		input.Options.Destination = p
		if _, err := createLink(testRequest(a, ctx, "reader", input)); !errors.Is(err, nas.Denied) {
			t.Fatalf("write delegation escaped to %s: %v", p, err)
		}
	}
	x := testRequest(a, ctx, "reader", obj{})
	x.r.URL.RawQuery = "mode=receive&path=/Studio/Inbox"
	b, e := browse(x)
	must(t, e)
	if !b.(obj)["canReceive"].(bool) || len(b.(obj)["nodes"].([]obj)) != 0 {
		t.Fatal("read-only child selectable")
	}
	for _, who := range []string{"reader", "service"} {
		stage(t, a, l, guest, who+"-blocked.txt", "private")
		a.cfg.SandboxACL[who][s.Inbox] = map[string]string{"reader": "", "service": "r"}[who]
		if f := processOne(t, a, "pending"); f.Attempted || f.Purged {
			t.Fatal("delivery after permission change")
		}
		delete(a.cfg.SandboxACL[who], s.Inbox)
	}
	installSettings(t, a, func(s *Settings) { s.Inbox = "/Studio/Project" })
	for _, p := range []string{s.Inbox, "/Studio/Project"} {
		if _, _, e := a.canReceive(ctx, "reader", p, ""); !errors.Is(e, nas.Denied) {
			t.Fatal("delegation moved with policy")
		}
	}
}

type discoveredStorage struct {
	nas.Storage
	roots []string
	calls int
}

func (d *discoveredStorage) WritableShares(_ context.Context, g nas.Grant) ([]string, error) {
	d.calls++
	if g.User != "service" {
		return nil, nas.Denied
	}
	if d.calls == 1 {
		return nil, nas.Expired
	}
	return d.roots, nil
}

func TestOptionalDestinationsRespectBothGrants(t *testing.T) {
	a := integration(t)
	ctx := t.Context()
	d := &discoveredStorage{Storage: a.store, roots: []string{"/Other"}}
	a.store = d
	must(t, os.Mkdir(filepath.Join(a.cfg.SandboxDir, "Other"), 0700))
	for _, user := range []string{"editor", "reader", "service"} {
		a.cfg.SandboxACL[user]["/Other"] = "rw"
	}
	allowed := func(who string, want bool) {
		t.Helper()
		_, _, err := a.canReceive(ctx, who, "/Other", "")
		if (err == nil) != want {
			t.Fatalf("%s wanted %t, got %v", who, want, err)
		}
	}
	allowed("editor", false)
	if d.calls != 0 {
		t.Fatal("discovery used without opt-in")
	}
	a.cfg.NAS.DiscoverShares = true
	installSettings(t, a, func(s *Settings) { s.AutoShares = true })
	allowed("editor", true)
	if d.calls != 2 {
		t.Fatal("service grant was not renewed")
	}
	a.cfg.SandboxACL["reader"]["/Other"] = "r"
	allowed("reader", false)
	a.cfg.SandboxACL["service"]["/Other"] = "r"
	allowed("editor", false)
	a.cfg.SandboxACL["service"]["/Other"] = "rw"
	for _, mode := range []string{"browse", "receive"} {
		x := testRequest(a, ctx, "editor", obj{})
		x.r.URL.RawQuery = "mode=" + mode + "&path=/Other"
		_, e := browse(x)
		if (e == nil) != (mode == "receive") {
			t.Fatalf("unexpected %s access: %v", mode, e)
		}
	}
	d.roots = nil
	allowed("editor", false)
	d.roots = []string{"/Other"}
	installSettings(t, a, func(s *Settings) { s.AutoShares = false })
	allowed("editor", false)
}
