package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"
)

func main() {
	log.SetFlags(log.LstdFlags | log.LUTC)
	if err := run(); err != nil {
		// Never write a connection string, request URL or database row to a log.
		var op *net.OpError
		if errors.As(err, &op) {
			log.Printf("network operation failed: %s", op.Op)
		} else if strings.HasPrefix(err.Error(), "pq:") {
			log.Print("database operation failed")
		} else {
			log.Print(err)
		}
		os.Exit(1)
	}
}
func run() error {
	cmd := "serve"
	if len(os.Args) > 1 {
		cmd = os.Args[1]
	}
	switch cmd {
	case "prepare-update":
		return requestUpdate()
	case "version":
		fmt.Println(version)
		return nil
	case "keygen":
		fmt.Println(ticket())
		return nil
	case "hash":
		b, err := io.ReadAll(io.LimitReader(os.Stdin, 1024))
		if err != nil {
			return err
		}
		p := strings.TrimSuffix(string(b), "\n")
		if len(p) < 12 || len(p) > 512 {
			return errors.New("password length")
		}
		fmt.Println(passwordHash(p))
		return nil
	case "languages":
		var a app
		if err := a.loadLang(); err != nil {
			return err
		}
		fmt.Println("OK", len(a.langs), len(a.langs["ca"]))
		return nil
	case "health":
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		c, e := readConfig(configPath())
		if e != nil {
			return e
		}
		_, p, e := net.SplitHostPort(c.Private)
		if e != nil {
			return e
		}
		req, _ := http.NewRequestWithContext(ctx, "GET", "http://127.0.0.1:"+p+"/healthz", nil)
		res, e := http.DefaultClient.Do(req)
		if e != nil {
			return e
		}
		defer res.Body.Close()
		if res.StatusCode != 200 {
			return errors.New("not_ready")
		}
		return nil
	case "serve", "migrate", "enroll-code", "reset-factor", "check", "check-directory", "validate-config":
	default:
		return errors.New("use serve, check, check-directory, validate-config, migrate, health, prepare-update, version, languages, keygen, hash, enroll-code or reset-factor")
	}
	c, e := readConfig(configPath())
	if e != nil {
		return e
	}
	if cmd == "validate-config" {
		return nil
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if cmd == "check-directory" {
		db, err := connect(ctx, c)
		if err != nil {
			return err
		}
		defer db.Close()
		result, err := c.checkDirectory(ctx, db)
		if err == nil {
			fmt.Println(toJSON(result))
		}
		return err
	}
	if cmd == "migrate" || cmd == "reset-factor" || cmd == "enroll-code" {
		key, e := readSecret(c.MasterKeyFile)
		if e != nil {
			return e
		}
		v, e := newVault(key)
		if e != nil {
			return e
		}
		db, e := connect(ctx, c)
		if e != nil {
			return e
		}
		defer db.Close()
		if e = migrate(ctx, db, c, v); e != nil {
			return e
		}
		if cmd == "migrate" {
			return nil
		}
		if len(os.Args) != 3 {
			return errors.New(cmd + " requires a team username")
		}
		who := os.Args[2]
		if _, ok := c.Team[who]; !ok {
			var imported bool
			if c.NAS.Directory == nil || db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM members WHERE name=$1 AND directory_uid IS NOT NULL)", who).Scan(&imported) != nil || !imported {
				return errors.New("unknown user")
			}
		}
		var code string
		e = transact(ctx, db, func(tx *sql.Tx) (e error) {
			if cmd == "reset-factor" {
				if e = resetFactor(ctx, tx, who); e != nil {
					return e
				}
			}
			if code, _, e = issueEnrollment(ctx, tx, v, who); e != nil {
				return e
			}
			return event(ctx, tx, "", "enroll_code", "", "", 0, who)
		})
		if asProblem(e).code == "has_factor" {
			return errors.New("the account already has a second factor, use reset-factor")
		}
		if e == nil {
			// The operator passes this code to the account holder. It expires in 24 hours.
			fmt.Println(code)
		}
		return e
	}
	a, err := initApp(ctx, c)
	if err != nil {
		return err
	}
	defer a.close()
	if cmd == "check" {
		g, n, err := a.checkService(ctx, c.NAS.Inbox)
		if err != nil {
			return err
		}
		if n.Path != c.NAS.Inbox || !n.Dir || !n.Read || !n.Write || n.Identity == "" {
			return errors.New("inbox_not_writable")
		}
		return a.store.CanCreate(ctx, g, n.Path, "ST-"+id()+".check")
	}
	if e = a.singleInstance(ctx); e != nil {
		return e
	}
	a.syncDirectory(ctx)
	return a.serve(ctx, stop)
}
func configPath() string {
	f := os.Getenv("ST_CONFIG")
	if f == "" {
		f = "config.local.json"
	}
	return f
}
func (a *app) serve(ctx context.Context, stop context.CancelFunc) error {
	if os.Getenv("ST_CONTAINER_UPDATES") == "1" {
		l, err := a.updateListener(ctx)
		if err != nil {
			return err
		}
		defer l.Close()
	}
	var listeners []net.Listener
	var servers []*http.Server
	addresses := []string{a.cfg.Private}
	if !a.cfg.singleDomain() {
		addresses = append(addresses, a.cfg.Public)
	}
	for i, addr := range addresses {
		listener, err := net.Listen("tcp", addr)
		if err != nil {
			for _, l := range listeners {
				l.Close()
			}
			return err
		}
		listeners = append(listeners, listener)
		servers = append(servers, &http.Server{Handler: a.router(i == 1), ReadHeaderTimeout: 8 * time.Second, ReadTimeout: 4 * time.Minute,
			IdleTimeout: 75 * time.Second, MaxHeaderBytes: 32768, BaseContext: func(net.Listener) context.Context { return ctx }})
	}
	var wg sync.WaitGroup
	run := func(fn func()) { wg.Add(1); go func() { defer wg.Done(); fn() }() }
	for i, s := range servers {
		run(func() {
			if err := s.Serve(listeners[i]); err != nil && !errors.Is(err, http.ErrServerClosed) {
				stop()
			}
		})
	}
	run(func() { a.watch(ctx, stop) })
	run(func() { a.maintain(ctx) })
	run(func() { a.mailWorker(ctx) })
	for i := 0; i < a.cfg.Workers; i++ {
		run(func() { a.worker(ctx) })
	}
	if len(a.cfg.TrustedProxies) == 0 && strings.HasPrefix(a.cfg.PublicURL, "https:") {
		log.Print("trusted_proxies_empty all clients behind the HTTPS proxy share the same limits")
	}
	log.Printf("SynoTransfer %s panel=%s public=%s", version, a.cfg.panelOrigin(), a.cfg.PublicURL)
	<-ctx.Done()
	deadline, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	for _, s := range servers {
		s.Shutdown(deadline)
	}
	wg.Wait()
	return nil
}
