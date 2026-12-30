package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"os"
	"sync"
	"sync/atomic"
	"time"

	"synotransfer/internal/nas"
)

type app struct {
	updates    updateGate
	db         *sql.DB
	cfg        Config
	directory  atomic.Pointer[directorySnapshot]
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
	scanner    *hashScanner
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
	if c.VirusTotal != nil {
		secret, e := readSecret(c.VirusTotal.KeyFile)
		if e != nil {
			return nil, errors.New("virustotal_key_unavailable")
		}
		if instance.scanner, e = newHashScanner(secret); e != nil {
			return nil, e
		}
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
	if a.cfg.NAS.Directory == nil {
		m, ok := a.cfg.Team[name]
		return m, ok && !m.Disabled
	}
	snapshot := a.directory.Load()
	if snapshot == nil || !now().Before(snapshot.until) {
		return TeamMember{}, false
	}
	m, ok := snapshot.members[name]
	return m, ok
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
	var grant nas.Grant
	var node nas.Node
	err := a.withService(ctx, func(g nas.Grant) error {
		n, err := a.store.Stat(ctx, g, p)
		if err == nil {
			grant, node = g, n
		}
		return err
	})
	return grant, node, err
}
func (a *app) forgetService(g nas.Grant) {
	a.smu.Lock()
	defer a.smu.Unlock()
	if a.service.ID == g.ID {
		a.service = nas.Grant{}
	}
}

// Retry a single expired service session, without retaining its folder list.
func (a *app) withService(ctx context.Context, check func(nas.Grant) error) error {
	for attempt := 0; attempt < 2; attempt++ {
		g, err := a.serviceGrant(ctx)
		if err != nil {
			return err
		}
		err = check(g)
		if !errors.Is(err, nas.Expired) {
			return err
		}
		a.forgetService(g)
	}
	return nas.Expired
}

// Resolve extra destinations at use time, independently of source discovery.
func (a *app) storageSettings(ctx context.Context, p string) (Settings, error) {
	s, _, err := a.settings(ctx)
	if err != nil || !s.AutoShares || nas.Allowed(p, a.cfg.NAS.Roots) {
		return s, err
	}
	discovery, ok := a.store.(interface {
		WritableShares(context.Context, nas.Grant) ([]string, error)
	})
	if !ok {
		return s, nil
	}
	err = a.withService(ctx, func(g nas.Grant) error {
		roots, err := discovery.WritableShares(ctx, g)
		if err == nil {
			s.Receive = append(s.Receive, roots...)
		}
		return err
	})
	return s, err
}

// Shared delivery is confined to the exact installation inbox. Changing
// the default in the dashboard never delegates writes to another path.
func (a *app) sharedInbox(s Settings, p string) bool {
	return a.cfg.NAS.SharedInbox && p == a.cfg.NAS.Inbox && p == s.Inbox
}

type deliveryAccess struct {
	service nas.Grant
	user    string
	shared  bool
	scope   *Link
}

func (a *app) canReceive(ctx context.Context, user, p, identity string) (deliveryAccess, nas.Node, error) {
	return a.checkDelivery(ctx, user, p, identity, nil)
}

func (a *app) checkDelivery(ctx context.Context, user, p, identity string, scope *Link) (deliveryAccess, nas.Node, error) {
	s, e := a.storageSettings(ctx, p)
	if e != nil {
		return deliveryAccess{}, nas.Node{}, e
	}
	return a.receiveAccess(ctx, s, user, p, identity, scope)
}

func (a *app) receiveAccess(ctx context.Context, s Settings, user, p, identity string, scope *Link) (deliveryAccess, nas.Node, error) {
	var none deliveryAccess
	var zero nas.Node
	if !nas.Allowed(p, s.Receive) {
		return none, zero, nas.Denied
	}
	u, e := a.scopedGrant(ctx, user, scope)
	if e != nil {
		return none, zero, e
	}
	folder, e := a.store.Stat(ctx, u, p)
	if e != nil {
		return none, zero, e
	}
	shared := a.sharedInbox(s, p)
	if !folder.Dir || !folder.Read || (!shared && !folder.Write) || folder.Identity == "" || folder.Path != p {
		return none, zero, nas.Denied
	}
	if identity != "" && identity != folder.Identity {
		return none, zero, nas.Changed
	}
	g, n, e := a.checkService(ctx, p)
	if e != nil {
		return none, zero, e
	}
	if !n.Dir || !n.Read || !n.Write || n.Identity != folder.Identity || n.Path != p {
		return none, zero, nas.Denied
	}
	access := deliveryAccess{service: g, user: user, shared: shared, scope: scope}
	if e = a.checkCreation(ctx, access, p, "ST-"+id()+".check"); e != nil {
		return none, zero, e
	}
	return access, folder, nil
}

// Only the worker creates children of a validated, unique batch directory.
// The service account never substitutes for the member's active NAS grant.
func (a *app) checkCreation(ctx context.Context, access deliveryAccess, folder, name string) error {
	u, err := a.scopedGrant(ctx, access.user, access.scope)
	if err != nil {
		return err
	}
	if !access.shared {
		if err = a.store.CanCreate(ctx, u, folder, name); err != nil {
			return err
		}
	} else if !nas.Inside(folder, a.cfg.NAS.Inbox) {
		return nas.Denied
	}
	return a.store.CanCreate(ctx, access.service, folder, name)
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
