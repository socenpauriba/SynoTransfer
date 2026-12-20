package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"runtime"
	"sync"
	"time"
)

// This abstract Unix socket is local to the Linux container's network
// namespace. Neither HTTP listener exposes an administrative update route.
const updateSocket = "@synotransfer-update-v1"

type updateGate struct {
	mu     sync.Mutex
	active int
	until  time.Time
}

func (g *updateGate) begin() bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	if time.Now().Before(g.until) {
		return false
	}
	g.active++
	return true
}

func (g *updateGate) end() {
	g.mu.Lock()
	g.active--
	g.mu.Unlock()
}

// Serialize the idle check with admission. Cover gaps between HTTP chunks,
// queued verification and an in-flight delivery, even after a process restart.
// If the updater disappears, normal operation resumes without intervention.
func (a *app) prepareUpdate(ctx context.Context) string {
	g := &a.updates
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.active != 0 || time.Now().Before(g.until) {
		return "busy"
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	var pending bool
	err := a.db.QueryRowContext(ctx, `SELECT EXISTS(
 SELECT 1 FROM files WHERE NOT purged AND
 (state IN ('verifying','delivering') OR (state='uploading' AND changed>now()-interval '2 minutes'))
 )`).Scan(&pending)
	if err != nil {
		return "error"
	}
	if pending {
		return "busy"
	}
	g.until = time.Now().Add(90 * time.Second)
	return "ready"
}

func (a *app) updateListener(ctx context.Context) (net.Listener, error) {
	if runtime.GOOS != "linux" {
		return nil, errors.New("container_updates_require_linux")
	}
	listener, err := net.Listen("unix", updateSocket)
	if err != nil {
		return nil, err
	}
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			conn.SetDeadline(time.Now().Add(4 * time.Second))
			fmt.Fprint(conn, a.prepareUpdate(ctx))
			conn.Close()
		}
	}()
	return listener, nil
}

func requestUpdate() error {
	if runtime.GOOS != "linux" {
		return errors.New("container_updates_require_linux")
	}
	conn, err := net.DialTimeout("unix", updateSocket, 3*time.Second)
	if err != nil {
		return err
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(5 * time.Second))
	b, err := io.ReadAll(io.LimitReader(conn, 16))
	if err != nil || (string(b) != "ready" && string(b) != "busy") {
		return errors.New("update_check_failed")
	}
	fmt.Println(string(b))
	return nil
}
