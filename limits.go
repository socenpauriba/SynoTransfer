package main

import (
	"context"
	"net"
	"net/http"
	"sync"
	"time"
)

// A single IPv6 customer controls at least a /64. Count it as one client.
func network(ip string) string {
	v := net.ParseIP(ip)
	if v == nil || v.To4() != nil {
		return ip
	}
	return v.Mask(net.CIDRMask(64, 128)).String() + "/64"
}

// Charge an attempt before checking a credential, so parallel guesses cannot
// share one allowance. After the free attempts each one doubles the wait.
func (a *app) attempt(ctx context.Context, key string, free int, base, limit time.Duration) (int, bool) {
	var n int
	e := a.db.QueryRowContext(ctx, `INSERT INTO counters(id,n,expires) VALUES($1,1,now()+interval '24 hours')
 ON CONFLICT(id) DO UPDATE SET n=CASE WHEN counters.expires<=now() THEN 1 ELSE counters.n+1 END,
 ready=CASE WHEN counters.expires>now() AND counters.n+1>=$2::int
   THEN now()+LEAST($3::float8*power(2,LEAST(counters.n+1-$2::int,20)),$4::float8)*interval '1 second' ELSE now() END,
 expires=now()+interval '24 hours'
 WHERE counters.ready<=now() OR counters.expires<=now() RETURNING n`,
		signed(a.vault.signing, "attempt:"+key), free, base.Seconds(), limit.Seconds()).Scan(&n)
	return n, e == nil
}
func (a *app) forgetAttempts(ctx context.Context, key string) {
	a.db.ExecContext(ctx, "DELETE FROM counters WHERE id=$1", signed(a.vault.signing, "attempt:"+key))
}

// Visitors share part of the slots and each one can only hold a few. The rest
// stay available to the team even when every public slot is stalled.
type transferSlots struct {
	mu            sync.Mutex
	limit, guests int
	each          int
	used, public  int
	clients       map[string]int
	freed         chan struct{}
	wait          time.Duration
}

func newSlots(limit int) *transferSlots {
	guests := max(1, limit-max(1, limit/4))
	return &transferSlots{limit: limit, guests: guests, each: min(3, max(1, guests-1)),
		clients: map[string]int{}, freed: make(chan struct{}), wait: 10 * time.Second}
}
func (s *transferSlots) count() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.used
}

// Return a channel that closes on the next release when there is no room.
func (s *transferSlots) take(keys []string) <-chan struct{} {
	s.mu.Lock()
	defer s.mu.Unlock()
	full := s.used >= s.limit || len(keys) > 0 && s.public >= s.guests
	for _, key := range keys {
		full = full || s.clients[key] >= s.each
	}
	if full {
		return s.freed
	}
	s.used++
	if len(keys) > 0 {
		s.public++
	}
	for _, key := range keys {
		s.clients[key]++
	}
	return nil
}
func (s *transferSlots) release(keys []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.used--
	if len(keys) > 0 {
		s.public--
	}
	for _, key := range keys {
		if s.clients[key]--; s.clients[key] == 0 {
			delete(s.clients, key)
		}
	}
	close(s.freed)
	s.freed = make(chan struct{})
}
func (s *transferSlots) acquire(ctx context.Context) (func(), error) {
	keys := clientKeys(ctx)
	timeout := time.NewTimer(s.wait)
	defer timeout.Stop()
	for {
		freed := s.take(keys)
		if freed == nil {
			return func() { s.release(keys) }, nil
		}
		select {
		case <-freed:
		case <-timeout.C:
			return nil, fail(429, "busy")
		case <-ctx.Done():
			return nil, fail(429, "busy")
		}
	}
}

// The team and internal jobs have no key and are only bound by the total.
func clientKeys(ctx context.Context) []string {
	x, ok := ctx.(*request)
	if !ok || !x.public {
		return nil
	}
	return []string{"visitor:" + x.visitor, "network:" + network(x.ip())}
}

// Renew the deadline for every small block. A client that stops reading loses
// the connection, while a slow one can finish a download of any size.
type steadyWriter struct {
	http.ResponseWriter
	control *http.ResponseController
	stall   time.Duration
}

func (a *app) steady(w http.ResponseWriter) *steadyWriter {
	s := &steadyWriter{w, http.NewResponseController(w), a.stall}
	s.arm()
	return s
}

// Test recorders do not support deadlines.
func (w *steadyWriter) arm()                        { _ = w.control.SetWriteDeadline(time.Now().Add(w.stall)) }
func (w *steadyWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }
func (w *steadyWriter) WriteHeader(status int) {
	w.arm()
	w.ResponseWriter.WriteHeader(status)
}
func (w *steadyWriter) Write(b []byte) (int, error) {
	total := 0
	for {
		w.arm()
		n, e := w.ResponseWriter.Write(b[:min(len(b), 256<<10)])
		total += n
		b = b[n:]
		if e != nil || len(b) == 0 {
			return total, e
		}
	}
}

// Remember that a path had this exact revision and digest a moment ago.
// Downloads still verify every block they send.
type verifiedCache struct {
	mu   sync.Mutex
	seen map[string]time.Time
}

const verifiedFor = 5 * time.Minute

func (c *verifiedCache) recent(o Original) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	t, ok := c.seen[sha(o.Path+"\x00"+o.stamp())]
	return ok && time.Since(t) < verifiedFor
}
func (c *verifiedCache) mark(o Original) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.seen) >= 50000 {
		for key, t := range c.seen {
			if time.Since(t) >= verifiedFor {
				delete(c.seen, key)
			}
		}
	}
	if c.seen == nil || len(c.seen) >= 50000 {
		c.seen = map[string]time.Time{}
	}
	c.seen[sha(o.Path+"\x00"+o.stamp())] = time.Now()
}
