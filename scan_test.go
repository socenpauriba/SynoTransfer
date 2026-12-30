package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

const (
	fakeKey   = "00112233445566778899aabbccddeeff00112233445566778899aabbccddeeff"
	cleanBody = `{"data":{"attributes":{"last_analysis_stats":{"malicious":0,"suspicious":0,"undetected":60,"harmless":2}}}}`
	badBody   = `{"data":{"attributes":{"last_analysis_stats":{"malicious":3,"suspicious":1,"undetected":60}}}}`
)

type fakeTotal struct {
	calls  atomic.Int32
	status int
	body   string
	digest string
}

func (f *fakeTotal) install(t *testing.T, a *app) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.calls.Add(1)
		f.digest = path.Base(r.URL.Path)
		if r.Method != "GET" || r.ContentLength > 0 || r.URL.RawQuery != "" || r.Header.Get("x-apikey") != fakeKey {
			t.Error("unexpected data sent to the lookup service")
		}
		w.WriteHeader(f.status)
		w.Write([]byte(f.body))
	}))
	t.Cleanup(srv.Close)
	s, err := newHashScanner(fakeKey)
	must(t, err)
	s.url, s.interval = srv.URL+"/files/", 0
	a.scanner = s
}

func TestHashLookup(t *testing.T) {
	for _, v := range []struct {
		status      int
		body, state string
		hits        int
	}{
		{200, cleanBody, "clean", 0},
		{200, badBody, "flagged", 4},
		{200, `{"data":{"attributes":{"last_analysis_stats":{}}}}`, "unknown", 0},
		{404, `{"error":{"code":"NotFoundError"}}`, "unknown", 0},
		{404, `<html>proxy</html>`, "", 0},
		{200, `<html>proxy</html>`, "", 0},
		{302, `{}`, "", 0},
		{401, `{"error":{"code":"WrongCredentialsError"}}`, "", 0},
		{429, `{"error":{"code":"QuotaExceededError"}}`, "", 0},
		{503, `{"error":{"code":"TransientError"}}`, "", 0},
	} {
		a := &app{}
		(&fakeTotal{status: v.status, body: v.body}).install(t, a)
		state, hits, err := a.scanner.lookup(t.Context(), sha("x"))
		if state != v.state || hits != v.hits || (err == nil) != (v.state != "") {
			t.Errorf("%d %s: %q %d %v", v.status, v.body, state, hits, err)
		}
	}
	for _, key := range []string{"", "short", fakeKey + "\r\nX: y"} {
		if _, err := newHashScanner(key); err == nil {
			t.Error("accepted a malformed key")
		}
	}
}

func TestScanTurns(t *testing.T) {
	s, err := newHashScanner(fakeKey)
	must(t, err)
	if wait, ok := s.turn("a"); wait != 0 || !ok {
		t.Fatal("first lookup delayed")
	}
	wait, ok := s.turn("b")
	if !ok || wait <= 0 || wait > scanInterval {
		t.Fatal("lookups not spaced")
	}
	if again, _ := s.turn("b"); again > wait {
		t.Fatal("a waiting file lost its turn")
	}
	s.turns["b"] = now()
	if wait, ok = s.turn("b"); wait != 0 || !ok || len(s.turns) != 0 {
		t.Fatal("turn not honoured")
	}
	// Two turns that expired while workers were busy must not fire together.
	must(t, s.pace(t.Context()))
	s.turns["x"], s.turns["y"] = now().Add(-time.Hour), now().Add(-time.Hour)
	if wait, ok = s.turn("x"); !ok || wait <= 0 || wait > scanInterval {
		t.Fatal("overdue turns released in a burst")
	}
	s.last = time.Time{}
	s.next = now().Add(scanMaxWait + time.Minute)
	if _, ok = s.turn("c"); ok {
		t.Fatal("unbounded queue")
	}
	s.next = now()
	if s.failed("d", errScan) <= 0 || s.failed("e", errScan) != 0 {
		t.Fatal("expected one retry and then a pause")
	}
	if _, ok = s.turn("d"); ok {
		t.Fatal("lookup during a pause")
	}
	s.until = now()
	if s.failed("d", errScan) != 0 {
		t.Fatal("pause not resumed on a further failure")
	}
}

func TestIncomingMalware(t *testing.T) {
	a := integration(t)
	fake := &fakeTotal{status: 200, body: badBody}
	fake.install(t, a)
	l, guest := createFixture(t, a)
	staged := stage(t, a, l, guest, "invoice.exe", "bad")
	f := processOne(t, a, "pending")
	if f.Reason != "malware" || f.Scan != "flagged" || f.ScanHits != 4 || f.Attempted || f.Purged || f.Destination != "" {
		t.Fatalf("suspicious file not held: %+v", f)
	}
	if fake.digest != sha("bad") {
		t.Fatal("wrong digest")
	}
	x := testRequest(a, t.Context(), "", nil)
	x.public, x.visitor, x.link = true, guest, l
	x.r.SetPathValue("id", l.ID)
	v, err := filesList(x)
	must(t, err)
	if body := toJSON(v); strings.Contains(body, "malware") || strings.Contains(body, "flagged") || !strings.Contains(body, "whyPending") || !strings.Contains(body, staged.ID) {
		t.Fatal("verdict disclosed to the visitor")
	}
	must(t, approve(t, a, f, "admin", "approve"))
	f = processOne(t, a, "saved")
	if f.Scan != "accepted" || fake.calls.Load() != 1 {
		t.Fatal("override not recorded")
	}
}

func TestDiscardMalware(t *testing.T) {
	a := integration(t)
	fake := &fakeTotal{status: 200, body: badBody}
	fake.install(t, a)
	l, guest := createFixture(t, a)
	stage(t, a, l, guest, "bad.exe", "bad")
	f := processOne(t, a, "pending")
	if approve(t, a, f, "editor", "discard") == nil || approve(t, a, f, "other", "discard") == nil {
		t.Fatal("discarded without administrative access to the folder")
	}
	must(t, approve(t, a, f, "admin", "discard"))
	f = reload(t, a, f)
	if _, err := a.spool.Stat(f.ID); f.State != "expired" || !f.Purged || !os.IsNotExist(err) {
		t.Fatal("staged malware retained")
	}
	if approve(t, a, f, "admin", "approve") == nil {
		t.Fatal("discarded file released")
	}
	// Other incidents still hold material somebody may be waiting for.
	fake.body = cleanBody
	a.cfg.SandboxACL["editor"][l.Opt.Destination] = "r"
	stage(t, a, l, guest, "good.txt", "good")
	if f = processOne(t, a, "pending"); approve(t, a, f, "admin", "discard") == nil {
		t.Fatal("discarded an ordinary delivery")
	}
}

func TestConnectionCheck(t *testing.T) {
	a := integration(t)
	fake := &fakeTotal{status: 200, body: badBody}
	fake.install(t, a)
	x := testRequest(a, t.Context(), "admin", obj{})
	if _, err := testScan(x); err == nil || fake.calls.Load() != 2 {
		t.Fatal("unknown hashes not verified")
	}
	fake.status, fake.body = 401, `{"error":{"code":"WrongCredentialsError"}}`
	if _, err := testScan(x); asProblem(err).code != "scan_key" {
		t.Fatal("rejected key not reported")
	}
}

// Approving an unrelated incident must not release a file that has since
// been detected.
func TestApprovalDoesNotSkipScan(t *testing.T) {
	a := integration(t)
	l, guest := createFixture(t, a)
	stage(t, a, l, guest, "a.bin", "bad")
	a.cfg.SandboxACL["editor"][l.Opt.Destination] = "r"
	f := processOne(t, a, "pending")
	if f.Reason == "malware" || f.Scan != "" {
		t.Fatal("scanned without a key")
	}
	(&fakeTotal{status: 200, body: badBody}).install(t, a)
	must(t, approve(t, a, f, "admin", "approve"))
	if f = processOne(t, a, "pending"); f.Reason != "malware" {
		t.Fatal("detection bypassed")
	}
	must(t, approve(t, a, f, "admin", "approve"))
	processOne(t, a, "saved")
}

func TestUnavailableScanDelivers(t *testing.T) {
	a := integration(t)
	fake := &fakeTotal{status: 429, body: `{"error":{"code":"QuotaExceededError"}}`}
	fake.install(t, a)
	l, guest := createFixture(t, a)
	stage(t, a, l, guest, "a.bin", "text")
	f := processOne(t, a, "verifying")
	if f.Retries != 0 || f.Scan != "" {
		t.Fatal("lookup failure consumed a delivery retry")
	}
	a.scanner.turns[f.ID] = now()
	execSQL(t, a, "UPDATE files SET retry_at=now() WHERE id=$1", f.ID)
	if f = processOne(t, a, "saved"); f.Scan != "unavailable" || fake.calls.Load() != 2 {
		t.Fatal("outage blocked a delivery or was not recorded")
	}
}

func TestQueuedScanReleasesWorker(t *testing.T) {
	a := integration(t)
	fake := &fakeTotal{status: 200, body: cleanBody}
	fake.install(t, a)
	l, guest := createFixture(t, a)
	a.scanner.next = now().Add(time.Minute)
	f := stage(t, a, l, guest, "a.bin", "text")
	processOne(t, a, "verifying")
	if fake.calls.Load() != 0 || a.processOne(t.Context()) {
		t.Fatal("waiting file still claimed")
	}
	if _, err := a.spool.Stat(f.ID); err != nil {
		t.Fatal("lost staged data")
	}
	a.scanner.turns[f.ID] = now()
	execSQL(t, a, "UPDATE files SET retry_at=now() WHERE id=$1", f.ID)
	if f = processOne(t, a, "saved"); f.Scan != "clean" {
		t.Fatal("not scanned")
	}
}

func TestScanPreferences(t *testing.T) {
	a := integration(t)
	fake := &fakeTotal{status: 200, body: badBody}
	fake.install(t, a)
	installSettings(t, a, func(s *Settings) { s.SkipIncomingScan = true })
	l, guest := createFixture(t, a)
	stage(t, a, l, guest, "a.bin", "text")
	if f := processOne(t, a, "saved"); f.Scan != "" || fake.calls.Load() != 0 {
		t.Fatal("scanned while disabled")
	}

	send := func() File {
		s, rev, err := a.settings(t.Context())
		must(t, err)
		v, err := createLink(testRequest(a, t.Context(), "editor", linkInput{Kind: "send", SettingsRevision: rev,
			Options: Options{Title: "Files", Brand: s.Brand, Protection: "open", Days: 7, Language: "ca", Expected: 1}}))
		must(t, err)
		return stage(t, a, v.(Link), "", "a.bin", "text")
	}
	send()
	if f := processOne(t, a, "ready"); f.Scan != "" {
		t.Fatal("outgoing files are opt-in")
	}
	installSettings(t, a, func(s *Settings) { s.ScanOutgoing = true })
	f := send()
	if f = processOne(t, a, "error"); f.Reason != "malware_send" || fake.calls.Load() != 1 {
		t.Fatal("suspicious upload not blocked")
	}
	retry := func() {
		x := testRequest(a, t.Context(), "editor", obj{"Action": "retry"})
		x.r.SetPathValue("id", f.Link)
		x.r.SetPathValue("file", f.ID)
		_, err := uploadAction(x)
		must(t, err)
	}
	// An outage during a retry cannot erase the detection.
	retry()
	a.scanner.until = now().Add(time.Minute)
	if f = processOne(t, a, "error"); f.Scan != "flagged" {
		t.Fatal("outage cleared a detection")
	}
	retry()
	a.scanner.until, a.scanner.next = time.Time{}, time.Time{}
	fake.body = cleanBody
	if f = processOne(t, a, "ready"); f.Scan != "clean" {
		t.Fatal("corrected verdict ignored")
	}
}

func TestLiveVirusTotal(t *testing.T) {
	file := os.Getenv("ST_VIRUSTOTAL_KEY_FILE")
	if file == "" {
		t.Skip("ST_VIRUSTOTAL_KEY_FILE is unset")
	}
	key, err := readSecret(file)
	must(t, err)
	s, err := newHashScanner(key)
	must(t, err)
	if state, _, err := s.lookup(t.Context(), eicarDigest); err != nil || state != "flagged" {
		t.Fatal(state, err)
	}
	if state, _, err := s.lookup(t.Context(), sha(ticket())); err != nil || state != "unknown" {
		t.Fatal(state, err)
	}
}
