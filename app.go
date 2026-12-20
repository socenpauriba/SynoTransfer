package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"sync"
	"time"

	"synotransfer/internal/nas"
)

type app struct {
	updates    updateGate
	db         *sql.DB
	cfg        Config
	vault      vault
	store      nas.Storage
	spool      *os.Root
	localRoot  *os.Root
	leader     *sql.Conn
	langs      map[string]map[string]string
	slots      chan struct{}
	authSlots  chan struct{}
	mediaSlots chan struct{}
	workerWake chan struct{}
	mailWake   chan struct{}
	smu        sync.Mutex
	service    nas.Grant
	password   string
	workMu     sync.Mutex
	folderMu   sync.Mutex
	active     map[string]struct{}
	sendMail   func(context.Context, string, Message) (string, error)
}

func initApp(ctx context.Context, c Config) (a *app, err error) {
	if err = c.validate(); err != nil {
		return nil, err
	}
	key, e := readSecret(c.MasterKeyFile)
	if e != nil {
		return nil, e
	}
	v, e := newVault(key)
	if e != nil {
		return nil, e
	}
	instance := &app{cfg: c, vault: v, workerWake: make(chan struct{}, 1), mailWake: make(chan struct{}, 1), slots: make(chan struct{}, c.Simultaneous),
		authSlots: make(chan struct{}, 3), mediaSlots: make(chan struct{}, 1), active: map[string]struct{}{}}
	defer func() {
		if err != nil {
			instance.close()
		}
	}()
	if e = instance.loadLang(); e != nil {
		return nil, e
	}
	if e = os.MkdirAll(c.Staging, 0700); e != nil {
		return nil, e
	}
	// Never change the permissions of a directory supplied by an operator.
	info, e := os.Lstat(c.Staging)
	if e != nil || !info.IsDir() || info.Mode().Perm()&0077 != 0 {
		return nil, errors.New("private_staging_directory_required")
	}
	if instance.spool, e = os.OpenRoot(c.Staging); e != nil {
		return nil, e
	}
	if c.Mode == "synology" {
		instance.store, e = nas.NewSynology(c.NAS.Host, c.NAS.IP, c.NAS.Port, c.NAS.Roots)
		if e != nil {
			return nil, e
		}
		if c.NAS.PasswordFile == "-" {
			b, err := io.ReadAll(io.LimitReader(os.Stdin, 2049))
			if err != nil || len(b) == 0 || len(b) > 2048 {
				return nil, errors.New("invalid_service_secret")
			}
			instance.password = string(b)
			clear(b)
		} else if instance.password, e = readSecret(c.NAS.PasswordFile); e != nil {
			return nil, e
		}
	} else {
		if instance.localRoot, e = os.OpenRoot(c.SandboxDir); e != nil {
			return nil, e
		}
		instance.password = ticket()
		instance.store = &nas.Sandbox{Root: instance.localRoot, ACL: c.SandboxACL, Check: func(u, p string) bool {
			if u == c.NAS.Service {
				return equal(p, instance.password)
			}
			m, ok := c.Team[u]
			return ok && !m.Disabled && matches(m.SandboxHash, p)
		}}
	}
	if instance.db, e = connect(ctx, c); e != nil {
		return nil, e
	}
	if e = migrate(ctx, instance.db, c, v); e != nil {
		return nil, e
	}
	if _, _, e = instance.settings(ctx); e != nil {
		return nil, e
	}
	instance.sendMail = instance.dispatch
	return instance, nil
}
func (a *app) close() {
	if a.service.ID != "" {
		ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
		a.store.Logout(ctx, a.service)
		cancel()
	}
	if a.leader != nil {
		a.leader.Close()
	}
	if a.db != nil {
		a.db.Close()
	}
	if a.spool != nil {
		a.spool.Close()
	}
	if a.localRoot != nil {
		a.localRoot.Close()
	}
}
func (a *app) member(name string) (TeamMember, bool) {
	m, ok := a.cfg.Team[name]
	return m, ok && !m.Disabled
}
func (a *app) serviceGrant(ctx context.Context) (nas.Grant, error) {
	a.smu.Lock()
	defer a.smu.Unlock()
	if a.service.ID == "" {
		g, err := a.store.Login(ctx, a.cfg.NAS.Service, a.password, "")
		if err != nil {
			return nas.Grant{}, err
		}
		a.service = g
	}
	return a.service, nil
}
func (a *app) checkService(ctx context.Context, p string) (nas.Grant, nas.Node, error) {
	for attempt := 0; attempt < 2; attempt++ {
		g, e := a.serviceGrant(ctx)
		if e != nil {
			return g, nas.Node{}, e
		}
		n, e := a.store.Stat(ctx, g, p)
		if !errors.Is(e, nas.Expired) {
			return g, n, e
		}
		a.smu.Lock()
		if a.service.ID == g.ID {
			a.service = nas.Grant{}
		}
		a.smu.Unlock()
	}
	return nas.Grant{}, nas.Node{}, nas.Expired
}
func (a *app) grant(ctx context.Context, user string) (nas.Grant, error) {
	if _, ok := a.member(user); !ok {
		return nas.Grant{}, nas.Denied
	}
	var box string
	err := a.db.QueryRowContext(ctx, "SELECT grant_box FROM members WHERE name=$1 AND valid_until>now()", user).Scan(&box)
	if err != nil || box == "" {
		return nas.Grant{}, nas.Expired
	}
	data, err := a.vault.open("grant:"+user, box)
	var g nas.Grant
	if err != nil || json.Unmarshal(data, &g) != nil || g.User != user || g.ID == "" {
		return nas.Grant{}, nas.Expired
	}
	return g, nil
}
func (a *app) canReceive(ctx context.Context, user, p, identity string) (nas.Grant, nas.Node, error) {
	var zero nas.Node
	s, _, e := a.settings(ctx)
	if e != nil || !nas.Allowed(p, s.Receive) {
		return nas.Grant{}, zero, nas.Denied
	}
	u, e := a.grant(ctx, user)
	if e != nil {
		return nas.Grant{}, zero, e
	}
	folder, e := a.store.Stat(ctx, u, p)
	if e != nil {
		return nas.Grant{}, zero, e
	}
	if !folder.Dir || !folder.Write || folder.Identity == "" || folder.Path != p {
		return nas.Grant{}, zero, nas.Denied
	}
	if identity != "" && identity != folder.Identity {
		return nas.Grant{}, zero, nas.Changed
	}
	g, n, e := a.checkService(ctx, p)
	if e != nil {
		return nas.Grant{}, zero, e
	}
	if !n.Dir || !n.Write || n.Identity != folder.Identity || n.Path != p {
		return nas.Grant{}, zero, nas.Denied
	}
	name := "ST-" + id() + ".check"
	for _, account := range []nas.Grant{u, g} {
		if e = a.store.CanCreate(ctx, account, p, name); e != nil {
			return nas.Grant{}, zero, e
		}
	}
	return g, folder, nil
}
func wake(ch chan struct{}) {
	select {
	case ch <- struct{}{}:
	default:
	}
}
func (a *app) linkURL(l Link) string {
	return fmt.Sprintf("%s/l/%s#%s", a.cfg.PublicURL, l.ID, signed(a.vault.signing, "link:"+l.ID))
}
func (a *app) slot() (func(), error) {
	select {
	case a.slots <- struct{}{}:
		return func() { <-a.slots }, nil
	default:
		return nil, fail(429, "busy")
	}
}
