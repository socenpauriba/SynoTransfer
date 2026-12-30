package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"
)

const (
	virusTotalURL = "https://www.virustotal.com/api/v3/files/"
	// The public API admits four lookups a minute. Leave a small margin.
	scanInterval = 16 * time.Second
	// Two hours of lookups roughly match the public daily quota. Files that
	// would have to wait longer are delivered and recorded as not checked.
	scanMaxWait = 2 * time.Hour
	scanPause   = 10 * time.Minute
	// SHA-256 of the harmless EICAR test file. Never embed its contents.
	eicarDigest = "275a021bbfb6489e54d471899f7db9d1663fc695ec2fe2a2c4538aabf651fd0f"
)

var scanKeyPattern = regexp.MustCompile(`^[0-9A-Za-z_-]{32,128}$`)
var errScan = errors.New("scan_unavailable")

// Only the SHA-256 digest is ever sent. File names and contents stay local.
type hashScanner struct {
	key, url string
	client   *http.Client
	mu       sync.Mutex
	interval time.Duration
	next     time.Time
	last     time.Time
	until    time.Time
	failures int
	turns    map[string]time.Time
}

func newHashScanner(key string) (*hashScanner, error) {
	if !scanKeyPattern.MatchString(key) {
		return nil, errors.New("invalid_virustotal_key")
	}
	return &hashScanner{key: key, url: virusTotalURL, interval: scanInterval, turns: map[string]time.Time{}, client: &http.Client{
		Timeout: 15 * time.Second,
		// Never forward the key to another address.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}, nil
}

// Reserve a turn without occupying a delivery worker. A positive wait means
// that the file must return to the queue. When ok is false, skip the lookup.
func (s *hashScanner) turn(file string) (wait time.Duration, ok bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	t := now()
	if t.Before(s.until) {
		delete(s.turns, file)
		return 0, false
	}
	at, waiting := s.turns[file]
	if !waiting {
		at = s.next
		if at.Before(t) {
			at = t
		}
		if at.Sub(t) > scanMaxWait {
			return 0, false
		}
		s.next = at.Add(s.interval)
	}
	// Turns may expire while the workers are busy. Never release a burst.
	if free := s.last.Add(s.interval); at.Before(free) {
		at = free
	}
	if at.After(t) {
		s.turns[file] = at
		return at.Sub(t), true
	}
	delete(s.turns, file)
	return 0, true
}

// Space the requests themselves. Reading a large file can delay a lookup
// long after its turn, so at most one wait per worker happens here.
func (s *hashScanner) pace(ctx context.Context) error {
	s.mu.Lock()
	at := s.last.Add(s.interval)
	if t := now(); at.Before(t) {
		at = t
	}
	s.last = at
	if free := at.Add(s.interval); s.next.Before(free) {
		s.next = free
	}
	s.mu.Unlock()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(time.Until(at)):
		return nil
	}
}

// A first failure gets a second attempt a minute later, which covers the
// per-minute quota. Repeated failures pause lookups and let deliveries go on.
func (s *hashScanner) failed(file string, err error) (wait time.Duration) {
	s.mu.Lock()
	defer s.mu.Unlock()
	t := now()
	s.failures++
	if s.failures < 2 {
		at := t.Add(time.Minute)
		if s.next.After(at) {
			at = s.next
		}
		s.next = at.Add(s.interval)
		s.turns[file] = at
		return at.Sub(t)
	}
	if !t.Before(s.until) {
		log.Printf("virustotal lookups paused: %v", err)
	}
	s.until = t.Add(scanPause)
	s.next = s.until
	clear(s.turns)
	return 0
}

// Account for a manual test without making the administrator wait.
func (s *hashScanner) used() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if t := now(); s.last.Before(t) {
		s.last = t
	}
	s.last = s.last.Add(s.interval)
}

// A working connection also ends a pause.
func (s *hashScanner) succeeded() {
	s.mu.Lock()
	s.failures = 0
	s.until = time.Time{}
	s.mu.Unlock()
}

func (s *hashScanner) lookup(ctx context.Context, digest string) (string, int, error) {
	if !digestPattern.MatchString(digest) {
		return "", 0, errScan
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.url+digest, nil)
	if err != nil {
		return "", 0, errScan
	}
	req.Header.Set("x-apikey", s.key)
	req.Header.Set("Accept", "application/json")
	res, err := s.client.Do(req)
	if err != nil {
		return "", 0, errScan
	}
	defer res.Body.Close()
	var body struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
		Data struct {
			Attributes struct {
				Stats map[string]int `json:"last_analysis_stats"`
			} `json:"attributes"`
		} `json:"data"`
	}
	bad := json.NewDecoder(io.LimitReader(res.Body, 16<<20)).Decode(&body)
	// A proxy's 404 page must not pass for an answer from the service.
	if res.StatusCode == 404 && bad == nil && body.Error.Code == "NotFoundError" {
		return "unknown", 0, nil
	}
	if res.StatusCode == 401 || res.StatusCode == 403 {
		return "", 0, fail(502, "scan_key")
	}
	if res.StatusCode == 429 {
		return "", 0, fail(502, "scan_quota")
	}
	if res.StatusCode != 200 || bad != nil {
		return "", 0, errScan
	}
	stats := body.Data.Attributes.Stats
	if hits := stats["malicious"] + stats["suspicious"]; hits > 0 {
		return "flagged", hits, nil
	}
	if stats["harmless"]+stats["undetected"] == 0 {
		return "unknown", 0, nil
	}
	return "clean", 0, nil
}

func (a *app) scans(s Settings, l Link) bool {
	if a.scanner == nil {
		return false
	}
	if l.Kind == "send" {
		return s.ScanOutgoing && l.State == "draft"
	}
	return l.Kind == "request" && !s.SkipIncomingScan
}

// A retried send asks again. An incoming file keeps its first verdict.
func pendingScan(l Link, f *File) bool {
	return f.Size > 0 && (f.Scan == "" || f.Scan == "flagged" && l.Kind == "send")
}

func (a *app) checkHash(ctx context.Context, f *File) (wait time.Duration) {
	if a.scanner.pace(ctx) != nil {
		// The service is stopping. Leave the file in the queue.
		return time.Second
	}
	result, hits, err := a.scanner.lookup(ctx, f.Digest)
	if err != nil {
		if wait = a.scanner.failed(f.ID, err); wait == 0 {
			f.markUnscanned()
		}
		return wait
	}
	a.scanner.succeeded()
	f.Scan, f.ScanHits = result, hits
	return 0
}

// Losing contact with the service never clears an earlier detection.
func (f *File) markUnscanned() {
	if f.Scan == "" {
		f.Scan = "unavailable"
	}
}

func (a *app) postpone(ctx context.Context, f *File, wait time.Duration) {
	_, _ = a.db.ExecContext(ctx, `UPDATE files SET state='verifying',lease_until=NULL,changed=now(),retry_at=now()+$1*interval '1 millisecond'
 WHERE id=$2 AND state='delivering'`, wait.Milliseconds()+1, f.ID)
}

// A visitor learns that the team is reviewing the file, not the verdict.
func (x *request) redact(files []File) []File {
	if x.public {
		for i := range files {
			files[i].Scan, files[i].ScanHits = "", 0
			if files[i].Reason == "malware" {
				files[i].Reason = ""
				if files[i].State == "pending" {
					files[i].Reason = "whyPending"
				}
			}
		}
	}
	return files
}

func testScan(x *request) (any, error) {
	if x.scanner == nil {
		return nil, invalid
	}
	if !x.allowed(x, "scan-test:"+x.user, 5, time.Minute) {
		return nil, fail(429, "busy")
	}
	// Check both answers that deliveries depend on. A random digest is unknown.
	for _, v := range [][2]string{{eicarDigest, "flagged"}, {sha(ticket()), "unknown"}} {
		x.scanner.used()
		result, _, err := x.scanner.lookup(x, v[0])
		if p := asProblem(err); err != nil && strings.HasPrefix(p.code, "scan_") {
			return nil, p
		}
		if err != nil || result != v[1] {
			return nil, fail(502, "scan_offline")
		}
	}
	x.scanner.succeeded()
	return obj{"ok": true}, nil
}
