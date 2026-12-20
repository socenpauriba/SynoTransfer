package main

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"time"

	_ "github.com/lib/pq"
)

//go:embed migrations/*.sql
var migrations embed.FS

func connect(ctx context.Context, c Config) (*sql.DB, error) {
	dsn, err := readSecret(c.DatabaseFile)
	if err != nil {
		return nil, err
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		return nil, errors.New("database_config")
	}
	db.SetMaxOpenConns(24)
	db.SetMaxIdleConns(8)
	db.SetConnMaxLifetime(45 * time.Minute)
	for i := 0; i < 20; i++ {
		if db.PingContext(ctx) == nil {
			return db, nil
		}
		select {
		case <-ctx.Done():
			db.Close()
			return nil, ctx.Err()
		case <-time.After(time.Second):
		}
	}
	db.Close()
	return nil, errors.New("database_unavailable")
}
func migrate(ctx context.Context, db *sql.DB, c Config, v vault) error {
	tx, e := db.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	if _, e = tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(6191213); CREATE TABLE IF NOT EXISTS migrations(name text PRIMARY KEY, digest text NOT NULL, applied timestamptz NOT NULL DEFAULT now())`); e != nil {
		return e
	}
	names, e := fs.Glob(migrations, "migrations/*.sql")
	if e != nil {
		return e
	}
	// Only a strict prefix of this binary's migration set is a valid starting
	// point. Never run old code on a newer schema, even in read-only checks.
	rows, e := tx.QueryContext(ctx, `SELECT name,digest FROM migrations ORDER BY name COLLATE "C"`)
	if e != nil {
		return e
	}
	var applied []string
	for rows.Next() {
		var name, digest string
		if e = rows.Scan(&name, &digest); e != nil {
			rows.Close()
			return e
		}
		if len(applied) >= len(names) || names[len(applied)] != name {
			rows.Close()
			return errors.New("incompatible_schema")
		}
		applied = append(applied, digest)
	}
	if e = rows.Err(); e != nil {
		return e
	}
	if len(applied) < len(names) {
		var idle bool
		if e = tx.QueryRowContext(ctx, "SELECT pg_try_advisory_xact_lock(6191214)").Scan(&idle); e != nil {
			return e
		}
		if !idle {
			return errors.New("migration_requires_idle_service")
		}
	}
	for i, name := range names {
		b, e := migrations.ReadFile(name)
		if e != nil {
			return e
		}
		hash := sha(string(b))
		if i < len(applied) {
			if applied[i] != hash {
				return fmt.Errorf("migration modified: %s", name)
			}
			continue
		}
		if _, e = tx.ExecContext(ctx, string(b)); e != nil {
			return fmt.Errorf("migration %s: %w", name, e)
		}
		if _, e = tx.ExecContext(ctx, "INSERT INTO migrations(name,digest) VALUES($1,$2)", name, hash); e != nil {
			return e
		}
	}
	binding := signed(v.signing, "database|"+c.backendID())
	if _, e = tx.ExecContext(ctx, "INSERT INTO installation(binding) VALUES($1) ON CONFLICT DO NOTHING", binding); e != nil {
		return e
	}
	var old string
	if e = tx.QueryRowContext(ctx, "SELECT binding FROM installation WHERE singleton").Scan(&old); e != nil || !equal(old, binding) {
		return errors.New("key_or_nas_changed")
	}
	if _, e = tx.ExecContext(ctx, "INSERT INTO settings(config) VALUES($1) ON CONFLICT DO NOTHING", toJSON(defaults(c))); e != nil {
		return e
	}
	for u := range c.Team {
		if _, e = tx.ExecContext(ctx, "INSERT INTO members(name) VALUES($1) ON CONFLICT DO NOTHING", u); e != nil {
			return e
		}
	}
	return tx.Commit()
}
func (a *app) singleInstance(ctx context.Context) error {
	// A single owner of the spool. Losing this connection stops the service.
	c, err := a.db.Conn(ctx)
	if err != nil {
		return err
	}
	var ok bool
	if err = c.QueryRowContext(ctx, "SELECT pg_try_advisory_lock(6191214)").Scan(&ok); err != nil || !ok {
		c.Close()
		return errors.New("another_instance")
	}
	a.leader = c
	_, err = a.db.ExecContext(ctx, `UPDATE files SET state=CASE WHEN attempted THEN 'uncertain' ELSE 'verifying' END,retry_at=now() WHERE state='delivering';
 UPDATE outbox SET status='uncertain',changed=now() WHERE status='sending'`)
	return err
}
func (a *app) watch(ctx context.Context, stop context.CancelFunc) {
	tick := time.NewTicker(5 * time.Second)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			x, cancel := context.WithTimeout(ctx, 4*time.Second)
			if e := a.leader.PingContext(x); e != nil {
				fmt.Fprintln(os.Stderr, "database_session_lost")
				stop()
			}
			cancel()
		}
	}
}
func transact(ctx context.Context, db *sql.DB, work func(*sql.Tx) error) error {
	tx, e := db.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	if e = work(tx); e != nil {
		return e
	}
	return tx.Commit()
}
func (a *app) allowed(ctx context.Context, key string, limit int, span time.Duration) bool {
	return a.consume(ctx, a.db, key, limit, span)
}
func (a *app) consume(ctx context.Context, db dbOps, key string, limit int, span time.Duration) bool {
	var hits int
	e := db.QueryRowContext(ctx, `INSERT INTO counters(id,n,expires) VALUES($1,1,now()+$2*interval '1 second')
 ON CONFLICT(id) DO UPDATE SET n=CASE WHEN counters.expires<=now() THEN 1 ELSE counters.n+1 END,
 expires=CASE WHEN counters.expires<=now() THEN excluded.expires ELSE counters.expires END RETURNING n`,
		signed(a.vault.signing, "limit:"+key), int(span.Seconds())).Scan(&hits)
	return e == nil && hits <= limit
}
