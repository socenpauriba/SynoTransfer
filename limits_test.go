package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"fmt"
	"image"
	"image/png"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/pquerna/otp/totp"
	"synotransfer/internal/nas"
)

func code(e error) string {
	if e == nil {
		return ""
	}
	return asProblem(e).code
}
func setPassword(a *app, user, password string) {
	m := a.cfg.Team[user]
	m.SandboxHash = passwordHash(password)
	a.cfg.Team[user] = m
}
func from(x *request, ip string) *request {
	x.r.RemoteAddr = net.JoinHostPort(ip, "4000")
	return x
}
func signIn(t *testing.T, a *app, ip, user, password string, cookies ...*http.Cookie) (obj, error) {
	t.Helper()
	x := from(testRequest(a, t.Context(), "", obj{"user": user, "password": password}), ip)
	for _, c := range cookies {
		x.r.AddCookie(c)
	}
	v, e := login(x)
	if e != nil {
		return nil, e
	}
	return v.(obj), nil
}

func TestEnrollmentNeedsCode(t *testing.T) {
	a := integration(t)
	setPassword(a, "admin", "stolen-password")
	begin := func() string {
		v, e := signIn(t, a, "192.0.2.1", "admin", "stolen-password")
		must(t, e)
		if v["enroll"] != true || v["secret"] != nil || v["qr"] != nil {
			t.Fatal("password reveals an authenticator secret")
		}
		return v["challenge"].(string)
	}
	setup := func(challenge, approval string) (string, error) {
		v, e := enroll(testRequest(a, t.Context(), "", obj{"challenge": challenge, "code": approval}))
		if e != nil {
			return "", e
		}
		return v.(obj)["secret"].(string), nil
	}
	confirm := func(challenge, secret string) error {
		v, e := totp.GenerateCode(secret, now())
		must(t, e)
		_, e = factor(testRequest(a, t.Context(), "", obj{"challenge": challenge, "code": v}))
		return e
	}
	issue := func() string {
		v, _, e := issueEnrollment(t.Context(), a.db, a.vault, "admin")
		must(t, e)
		return v
	}
	challenge := begin()
	if _, e := setup(challenge, ""); code(e) != "bad_enrollment" {
		t.Fatal("enrolled without a code", e)
	}
	if code(confirm(challenge, "JBSWY3DPEHPK3PXP")) != "challenge_expired" {
		t.Fatal("skipped the enrollment step")
	}
	foreign, _, e := issueEnrollment(t.Context(), a.db, a.vault, "editor")
	must(t, e)
	if _, e := setup(challenge, foreign); code(e) != "bad_enrollment" {
		t.Fatal("accepted the code of another account")
	}
	old := issue()
	execSQL(t, a, "UPDATE members SET enroll_until=now() WHERE name='admin'")
	if _, e := setup(challenge, old); code(e) != "bad_enrollment" {
		t.Fatal("accepted an expired code")
	}
	replaced, e := setup(challenge, issue())
	must(t, e)
	latest := issue()
	if code(confirm(challenge, replaced)) != "challenge_expired" {
		t.Fatal("a superseded code completed the enrollment")
	}
	first, second := begin(), begin()
	secret, e := setup(first, strings.ToLower(strings.ReplaceAll(latest, "-", " ")))
	must(t, e)
	other, e := setup(second, latest)
	must(t, e)
	must(t, confirm(first, secret))
	if code(confirm(second, other)) == "" || countRows(t, a, "SELECT count(*) FROM sessions WHERE name='admin'") != 1 {
		t.Fatal("one code enrolled two authenticators")
	}
	if countRows(t, a, "SELECT count(*) FROM members WHERE name='admin' AND enroll_code=''") != 1 ||
		countRows(t, a, "SELECT count(*) FROM outbox WHERE kind='enrolled'") != 1 {
		t.Fatal("code kept or account holder not notified")
	}
	x := testRequest(a, t.Context(), "other", obj{"user": "admin"})
	if _, e := createEnrollment(x); code(e) != "has_factor" {
		t.Fatal("an administrator could replace a second factor", e)
	}
	v, e := createEnrollment(testRequest(a, t.Context(), "admin", obj{"user": "reader"}))
	must(t, e)
	if len(v.(obj)["code"].(string)) != 19 || countRows(t, a, "SELECT count(*) FROM events WHERE action='enroll_code' AND actor='admin' AND reason='reader'") != 1 {
		t.Fatal("code not issued or not recorded")
	}
	waiting, e := a.unenrolled(t.Context())
	must(t, e)
	if len(waiting) != 3 {
		t.Fatal("wrong list of accounts without a second factor", len(waiting))
	}
}

func TestSignInBackoff(t *testing.T) {
	a := integration(t)
	setPassword(a, "editor", "correct-password")
	const secret = "JBSWY3DPEHPK3PXP"
	execSQL(t, a, "UPDATE members SET factor=$1 WHERE name='editor'", a.vault.seal("totp:editor", []byte(secret)))
	for i := range 6 {
		_, e := signIn(t, a, "2001:db8::"+fmt.Sprint(i+1), "editor", "wrong")
		if want := map[bool]string{true: "credentials", false: "too_many_attempts"}[i < 5]; code(e) != want {
			t.Fatalf("attempt %d from the same /64: %v", i, e)
		}
	}
	// Another network is not locked out, and wrong codes are counted across challenges.
	guesses := 0
	for i := range 4 {
		ip := fmt.Sprintf("192.0.2.%d", i+1)
		v, e := signIn(t, a, ip, "editor", "correct-password")
		must(t, e)
		for range 4 {
			_, e = factor(from(testRequest(a, t.Context(), "", obj{"challenge": v["challenge"], "code": "00000x"}), ip))
			if code(e) == "bad_code" {
				guesses++
			} else if code(e) != "too_many_attempts" {
				t.Fatal(e)
			}
		}
	}
	if guesses != 5 || countRows(t, a, "SELECT count(*) FROM outbox WHERE kind='factor_alert'") != 1 {
		t.Fatalf("%d guesses accepted", guesses)
	}
	// The wait doubles with the next failure and a correct code clears it.
	execSQL(t, a, "UPDATE counters SET ready=now()")
	x, ok := a.attempt(t.Context(), "factor:editor", 5, time.Minute, time.Hour)
	if !ok || x != 6 || countRows(t, a, "SELECT count(*) FROM counters WHERE ready BETWEEN now()+interval '110 seconds' AND now()+interval '121 seconds'") != 1 {
		t.Fatal("wait does not grow", x, ok)
	}
	execSQL(t, a, "UPDATE counters SET ready=now()")
	v, e := signIn(t, a, "192.0.2.77", "editor", "correct-password")
	must(t, e)
	otp, e := totp.GenerateCode(secret, now())
	must(t, e)
	y := testRequest(a, t.Context(), "", obj{"challenge": v["challenge"], "code": otp})
	_, e = factor(y)
	must(t, e)
	var device *http.Cookie
	for _, c := range y.w.(*httptest.ResponseRecorder).Result().Cookies() {
		if c.Name == deviceCookie {
			device = c
		}
	}
	// Exhaust the shared allowances, as an attacker behind the same proxy would.
	for range 70 {
		signIn(t, a, "192.0.2.77", "editor", "wrong")
		a.allowed(t.Context(), "account:editor", 60, 10*time.Minute)
	}
	if _, e = signIn(t, a, "192.0.2.77", "editor", "correct-password"); code(e) == "" {
		t.Fatal("no limit for an unknown browser")
	}
	v, e = signIn(t, a, "192.0.2.77", "editor", "correct-password", device)
	if e != nil {
		t.Fatal("account holder locked out of a known browser", e)
	}
	for range 5 {
		a.attempt(t.Context(), "factor:editor", 5, time.Minute, time.Hour)
	}
	for _, known := range []bool{false, true} {
		z := testRequest(a, t.Context(), "", obj{"challenge": v["challenge"], "code": "00000x"})
		if known {
			z.r.AddCookie(device)
		}
		if _, e = factor(z); code(e) != map[bool]string{false: "too_many_attempts", true: "bad_code"}[known] {
			t.Fatal("wrong allowance for the second factor", known, e)
		}
	}
	// A busy shared network must not consume the known device's second step.
	for range 40 {
		a.allowed(t.Context(), "factor_ip:192.0.2.77", 40, 5*time.Minute)
	}
	check := from(testRequest(a, t.Context(), "", obj{"challenge": v["challenge"], "code": "00000x"}), "192.0.2.77")
	if _, e = factor(check); code(e) != "busy" {
		t.Fatal("unknown browser ignored the shared network limit", e)
	}
	check = from(testRequest(a, t.Context(), "", obj{"challenge": v["challenge"], "code": "00000x"}), "192.0.2.77")
	check.r.AddCookie(device)
	if _, e = factor(check); code(e) != "bad_code" {
		t.Fatal("known browser shares another client's second factor limit", e)
	}
	setPassword(a, "admin", "correct-password")
	if _, e = signIn(t, a, "192.0.2.77", "admin", "correct-password", device); code(e) != "busy" {
		t.Fatal("device cookie valid for another account")
	}
	for in, want := range map[string]string{"192.0.2.1": "192.0.2.1", "2001:db8:1:2:3::4": "2001:db8:1:2::/64", "bad": "bad"} {
		if network(in) != want {
			t.Fatal(in, network(in))
		}
	}
}

func upload(t *testing.T, a *app, l Link, who string, size int64) (File, error) {
	t.Helper()
	x := guestRequest(t, a, l, who, batchInput{Key: id(), Files: []fileInput{{id(), size, sha("x")}}})
	v, e := createBatch(x)
	if e != nil {
		return File{}, e
	}
	return v.(obj)["files"].([]File)[0], nil
}
func guestRequest(t *testing.T, a *app, l Link, who string, body any) *request {
	x := testRequest(a, t.Context(), "", body)
	x.public, x.visitor, x.link = true, who, l
	x.r.SetPathValue("id", l.ID)
	return x
}
func firstBlockOf(t *testing.T, a *app, l Link, f File) error {
	t.Helper()
	data := make([]byte, min(f.Size, chunkSize))
	x := guestRequest(t, a, l, f.Who, nil)
	x.r.SetPathValue("file", f.ID)
	x.r.Body, x.r.ContentLength = io.NopCloser(bytes.NewReader(data)), int64(len(data))
	sum := sha256.Sum256(data)
	for k, v := range map[string]string{"Tus-Resumable": "1.0.0", "Content-Type": "application/offset+octet-stream", "Upload-Offset": "0",
		"Upload-Checksum": "sha256 " + base64.StdEncoding.EncodeToString(sum[:])} {
		x.r.Header.Set(k, v)
	}
	_, e := patchUpload(x)
	return e
}
func newVisitor(t *testing.T, a *app, l Link) (who, cookie string) {
	t.Helper()
	cookie = ticket()
	execSQL(t, a, `INSERT INTO visitors(id,link,revision,expires) VALUES($1,$2,1,now()+interval '1 day')`, sha(cookie), l.ID)
	return sha(cookie), cookie
}

func TestStagingIsShared(t *testing.T) {
	a := integration(t)
	l, one := createFixture(t, a)
	two, _ := newVisitor(t, a, l)
	three, _ := newVisitor(t, a, l)
	put := func(who string, size int64) (File, error) {
		f, e := upload(t, a, l, who, size)
		must(t, e)
		return f, firstBlockOf(t, a, l, f)
	}
	if countRows(t, a, "SELECT count(*) FROM files") != 0 {
		t.Fatal("unexpected files")
	}
	// Capacity is 32 MiB: 8 for a visitor with several files and 16 for a link.
	_, e := put(one, 5<<20)
	must(t, e)
	if _, e = put(one, 5<<20); asProblem(e).status != 507 {
		t.Fatal("one visitor exceeds its share", e)
	}
	_, e = put(two, 10<<20)
	must(t, e)
	if _, e = put(three, 5<<20); asProblem(e).status != 507 {
		t.Fatal("one link exceeds its share", e)
	}
	execSQL(t, a, "UPDATE files SET state='cancelled'")
	must(t, a.cleanup(t.Context()))

	// A single file may use the whole volume, but it cannot stay idle in it.
	large, e := put(one, a.cfg.Capacity)
	must(t, e)
	if _, e = put(two, 1000); asProblem(e).status != 507 {
		t.Fatal("capacity ignored", e)
	}
	execSQL(t, a, "UPDATE files SET changed=now()-interval '61 minutes' WHERE id=$1", large.ID)
	must(t, a.cleanup(t.Context()))
	if reload(t, a, large).State != "uploading" {
		t.Fatal("idle upload dropped without need")
	}
	_, e = put(two, 1000)
	must(t, e)
	if f := reload(t, a, large); f.State != "cancelled" || f.Reason != "idle" || !f.Purged {
		t.Fatal("idle upload still holds its space")
	}
	execSQL(t, a, "UPDATE files SET state='cancelled' WHERE NOT purged")
	must(t, a.cleanup(t.Context()))

	// Sending a block from time to time does not extend the reservation forever.
	slow, e := put(one, a.cfg.Capacity)
	must(t, e)
	execSQL(t, a, "UPDATE files SET reserved_at=now()-interval '11 hours' WHERE id=$1", slow.ID)
	must(t, a.cleanup(t.Context()))
	if reload(t, a, slow).State != "uploading" {
		t.Fatal("upload cancelled too early")
	}
	execSQL(t, a, "UPDATE files SET reserved_at=now()-interval '13 hours' WHERE id=$1", slow.ID)
	must(t, a.cleanup(t.Context()))
	if !reload(t, a, slow).Purged {
		t.Fatal("endless upload kept its reservation")
	}
}

func TestReclaimOnlyForReservationPressure(t *testing.T) {
	a := integration(t)
	link, who := createFixture(t, a)
	older, e := upload(t, a, link, who, 6<<20)
	must(t, e)
	must(t, firstBlockOf(t, a, link, older))
	other, second := createFixture(t, a)
	newer, e := upload(t, a, other, second, 6<<20)
	must(t, e)
	must(t, firstBlockOf(t, a, other, newer))
	execSQL(t, a, "UPDATE files SET changed=now()-interval '2 hours' WHERE id=$1", older.ID)
	execSQL(t, a, "UPDATE files SET changed=now()-interval '61 minutes' WHERE id=$1", newer.ID)
	x := guestRequest(t, a, link, who, nil)
	calls := 0
	e = x.reserving(func(tx *sql.Tx) error {
		calls++
		return fail(507, "space") // Same response as an I/O failure in patchUpload.
	})
	if code(e) != "space" || calls != 1 || reload(t, a, older).Purged || reload(t, a, newer).Purged {
		t.Fatal("unrelated write error discarded a resumable upload")
	}
	// No usable free space measurement means we cannot decide to reclaim.
	staging := a.cfg.Staging
	a.cfg.Staging = staging + "/missing"
	e = x.reserving(func(tx *sql.Tx) error { return a.reserve(x, tx, 1) })
	a.cfg.Staging = staging
	if code(e) != "space" || reload(t, a, older).Purged || reload(t, a, newer).Purged {
		t.Fatal("a missing volume triggered cleanup")
	}
	// Even cancelling both idle files would leave too little room.
	active, guest := createFixture(t, a)
	busy, e := upload(t, a, active, guest, 5<<20)
	must(t, e)
	must(t, firstBlockOf(t, a, active, busy))
	e = x.reserving(func(tx *sql.Tx) error { return a.reserve(x, tx, a.cfg.Capacity) })
	if code(e) != "space" || reload(t, a, older).State != "uploading" || reload(t, a, newer).State != "uploading" {
		t.Fatal("an impossible reservation discarded idle uploads")
	}
	// Only the oldest reservation is needed to fit the new file.
	third, visitor := createFixture(t, a)
	f, e := upload(t, a, third, visitor, 16<<20)
	must(t, e)
	must(t, firstBlockOf(t, a, third, f))
	if !reload(t, a, older).Purged || reload(t, a, newer).State != "uploading" {
		t.Fatal("reclaimed more than the missing space")
	}
}

func TestUnfinishedFilesAreBounded(t *testing.T) {
	a := integration(t)
	installSettings(t, a, func(s *Settings) { s.MaxFiles = 2 })
	l, one := createFixture(t, a)
	for range 4 {
		_, e := upload(t, a, l, one, 10)
		must(t, e)
	}
	if _, e := upload(t, a, l, one, 10); code(e) != "unfinished" {
		t.Fatal("unlimited unfinished files", e)
	}
	two, _ := newVisitor(t, a, l)
	_, e := upload(t, a, l, two, 10)
	must(t, e)
	execSQL(t, a, "UPDATE files SET state='cancelled' WHERE who=$1", one)
	_, e = upload(t, a, l, one, 10)
	must(t, e)
}

func TestTransferSlots(t *testing.T) {
	for _, c := range [][4]int{{1, 1, 1, 0}, {2, 1, 1, 1}, {3, 2, 1, 1}, {5, 4, 3, 1}, {8, 6, 3, 2}, {32, 24, 3, 8}} {
		s := newSlots(c[0])
		if s.guests != c[1] || s.each != c[2] || c[0]-s.guests != c[3] {
			t.Fatal(c, s.guests, s.each)
		}
	}
	a := &app{cfg: fixtureConfig(t)}
	guest := func(who, ip string) *request {
		x := from(testRequest(a, t.Context(), "", nil), ip)
		x.public, x.visitor = true, who
		return x
	}
	s := newSlots(5)
	s.wait = 20 * time.Millisecond
	var held []func()
	hold := func(ctx context.Context) error {
		release, e := s.acquire(ctx)
		if e == nil {
			held = append(held, release)
		}
		return e
	}
	for i := range 3 {
		must(t, hold(guest(fmt.Sprint(i), "192.0.2.1")))
	}
	if hold(guest("9", "192.0.2.1")) == nil {
		t.Fatal("one network took every public slot")
	}
	must(t, hold(guest("9", "192.0.2.2")))
	if hold(guest("10", "192.0.2.3")) == nil {
		t.Fatal("visitors took the slot of the team")
	}
	must(t, hold(t.Context()))
	if hold(t.Context()) == nil {
		t.Fatal("limit exceeded")
	}
	s.wait = 5 * time.Second
	time.AfterFunc(20*time.Millisecond, held[0])
	must(t, hold(guest("10", "192.0.2.3")))
	for _, release := range held[1:] {
		release()
	}
	if s.count() != 0 || s.public != 0 || len(s.clients) != 0 {
		t.Fatal("slots lost")
	}
}

func listen(t *testing.T, a *app, readTimeout time.Duration) string {
	t.Helper()
	l, e := net.Listen("tcp", "127.0.0.1:0")
	must(t, e)
	a.cfg.PublicURL = "http://" + l.Addr().String()
	s := &http.Server{Handler: a.router(true), ReadTimeout: readTimeout, IdleTimeout: time.Minute}
	go s.Serve(l)
	t.Cleanup(func() { s.Close() })
	return l.Addr().String()
}

func TestStalledDownload(t *testing.T) {
	a := integration(t)
	s, rev, e := a.settings(t.Context())
	must(t, e)
	v, e := createLink(testRequest(a, t.Context(), "editor", linkInput{Kind: "send", Options: Options{Title: "x", Brand: s.Brand, Protection: "open", Days: 7, Language: "ca", Expected: 1}, SettingsRevision: rev}))
	must(t, e)
	l := v.(Link)
	stage(t, a, l, "", "big.bin", strings.Repeat("z", 28<<20))
	f := processOne(t, a, "ready")
	execSQL(t, a, "UPDATE links SET state='active' WHERE id=$1", l.ID)
	a.stall = 400 * time.Millisecond
	// The read timeout is shorter than the paced download below.
	addr := listen(t, a, 300*time.Millisecond)
	_, cookie := newVisitor(t, a, l)
	// Linux negotiates the TCP receive window during connect. Shrinking it
	// afterwards can stall even a client that is actively reading.
	dialer := net.Dialer{Control: func(_, _ string, raw syscall.RawConn) error {
		var optErr error
		if err := raw.Control(func(fd uintptr) {
			optErr = syscall.SetsockoptInt(int(fd), syscall.SOL_SOCKET, syscall.SO_RCVBUF, 4096)
		}); err != nil {
			return err
		}
		return optErr
	}}
	get := func(path string) (net.Conn, *bufio.Reader) {
		c, e := dialer.DialContext(t.Context(), "tcp", addr)
		must(t, e)
		t.Cleanup(func() { c.Close() })
		_, e = fmt.Fprintf(c, "GET %s HTTP/1.1\r\nHost: %s\r\nCookie: st_guest=%s\r\n\r\n", path, addr, cookie)
		must(t, e)
		return c, bufio.NewReader(c)
	}
	path := "/api/l/" + l.ID + "/download/" + f.ID + "?v=" + f.Digest
	get(path)
	for end := time.Now().Add(10 * time.Second); a.slots.count() == 0; time.Sleep(5 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("download did not start")
		}
	}
	for end := time.Now().Add(10 * time.Second); a.slots.count() != 0; time.Sleep(20 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("a stalled reader keeps its slot")
		}
	}
	// A slow but steady reader finishes, and its connection stays usable.
	c, r := get(path)
	res, e := http.ReadResponse(r, nil)
	must(t, e)
	if res.StatusCode != http.StatusOK || res.ContentLength != f.Size {
		t.Fatal("wrong download response", res.StatusCode, res.ContentLength)
	}
	digest := sha256.New()
	total := int64(0)
	for total < f.Size {
		n, e := io.CopyN(digest, res.Body, min(f.Size-total, 4<<20))
		if e != nil {
			t.Fatalf("download interrupted after %d of %d bytes: %v", total+n, f.Size, e)
		}
		total += n
		time.Sleep(200 * time.Millisecond)
	}
	must(t, res.Body.Close())
	if fmt.Sprintf("%x", digest.Sum(nil)) != f.Digest {
		t.Fatal("paced download content changed")
	}
	time.Sleep(600 * time.Millisecond)
	_, e = fmt.Fprintf(c, "HEAD %s HTTP/1.1\r\nHost: %s\r\nCookie: st_guest=%s\r\n\r\n", path, addr, cookie)
	must(t, e)
	res, e = http.ReadResponse(r, &http.Request{Method: "HEAD"})
	must(t, e)
	if res.StatusCode != 200 {
		t.Fatal("expired deadline affects the next request", res.StatusCode)
	}
}

// A request that takes longer than the stall limit still gets its reply.
func TestSlowHandlerReplies(t *testing.T) {
	a := &app{stall: 80 * time.Millisecond}
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w = a.steady(w)
		time.Sleep(250 * time.Millisecond)
		w.WriteHeader(204)
	}))
	defer s.Close()
	for range 2 {
		res, e := http.Get(s.URL)
		must(t, e)
		res.Body.Close()
		if res.StatusCode != 204 {
			t.Fatal(res.StatusCode)
		}
	}
}

func TestUnauthenticatedBodies(t *testing.T) {
	a := integration(t)
	big := obj{"id": strings.Repeat("a", 20<<10), "user": strings.Repeat("a", 20<<10), "challenge": strings.Repeat("a", 20<<10)}
	for name, h := range map[string]handler{"login": login, "factor": factor, "enroll": enroll, "access": accessLink} {
		x := testRequest(a, t.Context(), "", big)
		if _, e := h(x); e == nil {
			t.Fatal(name)
		}
		if rest, _ := io.ReadAll(x.r.Body); len(rest) == 0 && x.r.ContentLength > 0 {
			t.Fatal(name, "read the whole body")
		}
	}
	x := testRequest(a, t.Context(), "", obj{"code": strings.Repeat("a", 17<<10)})
	var in struct{ Code string }
	if x.readSmall(&in) == nil {
		t.Fatal("large body accepted")
	}
	must(t, testRequest(a, t.Context(), "", obj{"code": strings.Repeat("a", 17<<10)}).read(&in))
}

type meteredStorage struct {
	nas.Storage
	read int64
}

func (s *meteredStorage) Open(ctx context.Context, g nas.Grant, p string, o, n, size int64) (io.ReadCloser, error) {
	s.read += n
	return s.Storage.Open(ctx, g, p, o, n, size)
}

func TestVisitsReuseVerification(t *testing.T) {
	for _, automatic := range []bool{true, false} {
		a := integration(t)
		fixtureOriginal(t, a, "a.bin", bytes.Repeat([]byte("q"), 1<<20))
		x := publicOriginal(t, a, true, automatic)
		x.public, x.visitor = true, id()
		meter := &meteredStorage{Storage: a.store}
		a.store = meter
		view := func() []downloadEntry {
			t.Helper()
			items, e := x.downloadEntries()
			must(t, e)
			return items
		}
		for range 5 {
			if len(view()) != 1 {
				t.Fatal("missing original")
			}
		}
		if meter.read != 1<<20 {
			t.Fatalf("five visits read %d bytes", meter.read)
		}
		// A new revision is read once if it is published, and never before approval.
		meter.read = 0
		fixtureOriginal(t, a, "a.bin", bytes.Repeat([]byte("r"), 2<<20))
		fixtureOriginal(t, a, "b.bin", bytes.Repeat([]byte("s"), 1<<20))
		want, visible := int64(3<<20), 2
		if !automatic {
			want, visible = 0, 0
		}
		for range 3 {
			if n := len(view()); n != visible {
				t.Fatal("unexpected originals", automatic, n)
			}
		}
		if meter.read != want {
			t.Fatal("unexpected reads", automatic, meter.read)
		}
		if _, changes, e := a.refresh(t.Context(), x.link, nil); e != nil || !automatic && len(changes) != 2 {
			t.Fatal("changes hidden from the owner", e, len(changes))
		}
	}
	a := integration(t)
	fixtureOriginal(t, a, "a.txt", []byte("a"))
	x := publicOriginal(t, a, true, true)
	x.public, x.visitor = true, id()
	for i := range 61 {
		if _, e := viewLink(x); (e == nil) != (i < 60) {
			t.Fatal(i, e)
		}
	}
	// Resuming a ZIP many times does not consume the visits.
	for range 70 {
		if _, e := x.downloadEntries(); e != nil {
			t.Fatal(e)
		}
	}
}

func TestMediaQuotaAndCleanup(t *testing.T) {
	a := integration(t)
	var picture bytes.Buffer
	must(t, png.Encode(&picture, image.NewGray(image.Rect(0, 0, 4, 4))))
	put := func() (string, error) {
		x := testRequest(a, t.Context(), "editor", nil)
		x.r.Body = io.NopCloser(bytes.NewReader(picture.Bytes()))
		v, e := putImage(x)
		if e != nil {
			return "", e
		}
		return v.(obj)["id"].(string), nil
	}
	used, e := put()
	must(t, e)
	unused, e := put()
	must(t, e)
	l, _ := createFixture(t, a)
	brand := l.Opt.Brand
	brand.Logo = used
	s, rev, e := a.settings(t.Context())
	must(t, e)
	v, e := createLink(testRequest(a, t.Context(), "editor", linkInput{Kind: "send", Options: Options{Title: "x", Brand: brand, Protection: "open", Days: 7, Language: "ca", Expected: 1}, SettingsRevision: rev}))
	must(t, e)
	execSQL(t, a, "UPDATE links SET state='revoked' WHERE id=$1", v.(Link).ID)
	general, e := put()
	must(t, e)
	s.Brand.Art = general
	installSettings(t, a, func(current *Settings) { *current = s })
	execSQL(t, a, "UPDATE media SET created=now()-interval '2 days'")
	recent, e := put()
	must(t, e)
	must(t, a.cleanup(t.Context()))
	if countRows(t, a, "SELECT count(*) FROM media WHERE id IN ($1,$2,$3)", used, general, recent) != 3 || countRows(t, a, "SELECT count(*) FROM media WHERE id=$1", unused) != 0 {
		t.Fatal("wrong images removed")
	}
	execSQL(t, a, "INSERT INTO media(id,creator,content,kind) VALUES($1,'editor',convert_to(repeat('a',$2),'UTF8'),'image/png')", id(), mediaQuota-200)
	if _, e = put(); code(e) != "" && code(e) != "image_quota" {
		t.Fatal(e)
	}
	for range 4 {
		_, e = put()
	}
	if code(e) != "image_quota" {
		t.Fatal("no quota", e)
	}
}

func TestLinkPasswordLimit(t *testing.T) {
	a := integration(t)
	l, _ := createFixture(t, a)
	execSQL(t, a, `UPDATE links SET options=jsonb_set(options,'{protection}','"password"'),password=$1 WHERE id=$2`, passwordHash("a-long-password"), l.ID)
	secret := signed(a.vault.signing, "link:"+l.ID)
	try := func(ip string) error {
		_, e := accessLink(from(testRequest(a, t.Context(), "", obj{"id": l.ID, "secret": secret, "password": "a-long-password"}), ip))
		return e
	}
	must(t, try("192.0.2.1"))
	for range 300 {
		a.allowed(t.Context(), "password-link:"+l.ID, 300, time.Hour)
	}
	if code(try("198.51.100.1")) != "busy" {
		t.Fatal("no limit across networks")
	}
}
