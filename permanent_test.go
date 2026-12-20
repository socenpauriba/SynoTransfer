package main

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/pquerna/otp/totp"
	"synotransfer/internal/nas"
)

func allowPermanent(t *testing.T, a *app, kind string, allow bool) {
	t.Helper()
	installSettings(t, a, func(s *Settings) {
		p := s.Policies[kind]
		p.Permanent = allow
		s.Policies[kind] = p
	})
}

func lifetimeChange(t *testing.T, a *app, l Link, action string, days any) (Link, error) {
	t.Helper()
	body := obj{"action": action, "revision": l.EditVersion}
	if days != "missing" {
		body["days"] = days
	}
	x := testRequest(a, t.Context(), l.Owner, body)
	x.r.SetPathValue("id", l.ID)
	v, err := manageLink(x)
	if err != nil {
		return Link{}, err
	}
	return v.(Link), nil
}

func TestPermanentLifetime(t *testing.T) {
	for _, kind := range []string{"send", "request", "share"} {
		t.Run(kind, func(t *testing.T) {
			a := integration(t)
			ctx := t.Context()
			fixtureOriginal(t, a, "art.txt", []byte("original"))
			for _, k := range []string{"send", "request", "share"} {
				allowPermanent(t, a, k, k != kind)
			}
			s, rev, e := a.settings(ctx)
			must(t, e)
			in := linkInput{Kind: kind, SettingsRevision: rev, Options: Options{
				Title: "Art", Language: "ca", Brand: s.Brand, Protection: "open", Expected: 1,
				Sources: []string{"/Studio/Originals"}, Days: 0, MaxUses: 2,
			}}
			if _, err := createLink(testRequest(a, ctx, "editor", in)); err == nil {
				t.Fatal("a different link type enabled this permanent link")
			}
			allowPermanent(t, a, kind, true)
			s, in.SettingsRevision, e = a.settings(ctx)
			must(t, e)
			var body obj
			must(t, json.Unmarshal([]byte(toJSON(in)), &body))
			opt := body["options"].(map[string]any)
			for _, v := range []any{nil, "missing", -1, s.Policies[kind].MaxDays + 1} {
				opt["days"] = v
				if v == "missing" {
					delete(opt, "days")
				}
				if _, err := createLink(testRequest(a, ctx, "editor", body)); err == nil {
					t.Fatalf("invalid lifetime accepted %v", v)
				}
			}
			value, e := createLink(testRequest(a, ctx, "editor", in))
			must(t, e)
			l := value.(Link)
			var copy File
			if kind == "send" {
				stage(t, a, l, "", "sample.txt", "bytes")
				copy = processOne(t, a, "ready")
				allowPermanent(t, a, kind, false)
				if _, err := lifetimeChange(t, a, l, "publish", nil); err == nil {
					t.Fatal("published despite policy change")
				}
				allowPermanent(t, a, kind, true)
				l, e = lifetimeChange(t, a, l, "publish", nil)
				must(t, e)
			}
			if !l.live() || l.URL == "" || l.Expires != nil || l.Opt.Days != 0 {
				t.Fatal("expected an active, undated link")
			}
			url := l.URL
			execSQL(t, a, "UPDATE links SET created=now()-interval '25 years' WHERE id=$1", l.ID)
			must(t, a.cleanup(ctx))
			if kind == "send" && reload(t, a, copy).Purged {
				t.Fatal("cleaned up an active copy")
			}
			for _, v := range []any{nil, "missing", -1, s.Policies[kind].MaxDays + 1} {
				if _, err := lifetimeChange(t, a, l, "extend", v); err == nil {
					t.Fatalf("invalid edit accepted %v", v)
				}
			}
			allowPermanent(t, a, kind, false)
			if !a.linkOK(ctx, l) {
				t.Fatal("policy change silently closed a published link")
			}
			l, e = lifetimeChange(t, a, l, "extend", 2)
			must(t, e)
			if l.Expires == nil || l.Opt.Days != 2 || l.URL != url || !l.live() {
				t.Fatal("failed to restore finite lifetime")
			}
			if _, err := lifetimeChange(t, a, l, "extend", 0); err == nil {
				t.Fatal("policy bypass during edit")
			}
			allowPermanent(t, a, kind, true)
			before := l
			l, e = lifetimeChange(t, a, l, "extend", 0)
			must(t, e)
			if _, err := lifetimeChange(t, a, before, "extend", 2); err == nil {
				t.Fatal("stale edit accepted")
			}
			saved, e := getLink(ctx, a.db, l.ID, false)
			must(t, e)
			if l.URL != url || saved.Expires != nil || saved.Opt.Days != 0 || saved.Revision != before.Revision || saved.Opt.MaxUses != 2 {
				t.Fatal("lifetime change lost link state")
			}
			l, e = lifetimeChange(t, a, l, "revoke", nil)
			must(t, e)
			if _, err := lifetimeChange(t, a, l, "extend", 0); err == nil {
				t.Fatal("reopened revoked link")
			}
			must(t, a.cleanup(ctx))
			if kind == "send" && !reload(t, a, copy).Purged {
				t.Fatal("retained revoked copy")
			}
		})
	}
}

func TestExpiredLinkCannotBecomePermanent(t *testing.T) {
	a := integration(t)
	l, _ := createFixture(t, a)
	execSQL(t, a, "UPDATE links SET expires=now()-interval '1 second' WHERE id=$1", l.ID)
	if _, e := lifetimeChange(t, a, l, "extend", 0); e == nil {
		t.Fatal("reopened expired link before cleanup")
	}
}

type grantProbe struct {
	nas.Storage
	checked, closed int
	err             error
	beforeReturn    func()
}

func (s *grantProbe) Validate(ctx context.Context, g nas.Grant) error {
	s.checked++
	if s.beforeReturn != nil {
		s.beforeReturn()
	}
	if s.err != nil {
		return s.err
	}
	return s.Storage.Validate(ctx, g)
}
func (s *grantProbe) Logout(ctx context.Context, g nas.Grant) error {
	s.closed++
	return s.Storage.Logout(ctx, g)
}

func pastGrant(t *testing.T, a *app) *grantProbe {
	t.Helper()
	box := a.vault.seal("totp:editor", []byte("JBSWY3DPEHPK3PXP"))
	execSQL(t, a, "UPDATE members SET factor=$1,valid_until=now()-interval '1 day' WHERE name='editor'", box)
	probe := &grantProbe{Storage: a.store}
	a.store = probe
	return probe
}

func TestPermanentDeliveryIsScoped(t *testing.T) {
	a := integration(t)
	ctx := t.Context()
	l, visitor := createFixture(t, a)
	l, e := lifetimeChange(t, a, l, "extend", 0)
	must(t, e)
	dated, _ := createFixture(t, a)
	probe := pastGrant(t, a)
	must(t, a.cleanup(ctx))
	if probe.checked != 1 || probe.closed != 0 {
		t.Fatal("did not validate the permanent owner's session")
	}
	for _, scope := range []*Link{nil, &dated, {ID: id(), Owner: l.Owner, State: "active", Kind: "request"}} {
		if _, e = a.scopedGrant(ctx, "editor", scope); !errors.Is(e, nas.Expired) {
			t.Fatal("leaked extended access")
		}
	}
	if _, _, e = a.canReceive(ctx, l.Owner, l.Opt.Destination, ""); !errors.Is(e, nas.Expired) {
		t.Fatal("ordinary browsing grant extended")
	}
	stage(t, a, l, visitor, "one.txt", "one")
	processOne(t, a, "saved")
	a.cfg.SandboxACL["editor"]["/Studio/Project"] = "r"
	stage(t, a, l, visitor, "two.txt", "two")
	if f := processOne(t, a, "pending"); f.Attempted || f.Reason == "grant_expired" {
		t.Fatal("creator ACL ignored")
	}
	_, e = lifetimeChange(t, a, l, "extend", 3)
	must(t, e)
	if _, e = a.scopedGrant(ctx, "editor", &l); !errors.Is(e, nas.Expired) {
		t.Fatal("stale permanent link authorized")
	}
	must(t, a.cleanup(ctx))
	if probe.closed != 1 {
		t.Fatal("retained a session after the last permanent request was dated")
	}
}

func TestPermanentOriginalPermissions(t *testing.T) {
	a := integration(t)
	ctx := t.Context()
	fixtureOriginal(t, a, "art.txt", []byte("original"))
	allowPermanent(t, a, "share", true)
	l, e := lifetimeChange(t, a, publicOriginal(t, a, true, true).link, "extend", 0)
	must(t, e)
	probe := pastGrant(t, a)
	must(t, a.cleanup(ctx))
	files, _, e := a.refresh(ctx, l, nil)
	must(t, e)
	if len(files) != 1 {
		t.Fatal("missing share after ordinary timeout")
	}
	_, e = a.checkOriginal(ctx, l, files[0])
	must(t, e)
	a.cfg.SandboxACL["editor"]["/Studio/Originals"] = ""
	if _, e = a.checkOriginal(ctx, l, files[0]); e == nil {
		t.Fatal("lost file permission was bypassed")
	}
	m := a.cfg.Team["editor"]
	m.Publish = false
	a.cfg.Team["editor"] = m
	must(t, a.cleanup(ctx))
	if probe.closed != 1 {
		t.Fatal("retained session without publishing rights")
	}
}

func TestRenewalRespectsRevocation(t *testing.T) {
	for _, action := range []string{"disconnect", "reset", "revoked", "blocked", "disabled", "expired", "denied", "offline", "rotated"} {
		t.Run(action, func(t *testing.T) {
			a := integration(t)
			ctx := t.Context()
			l, _ := createFixture(t, a)
			l, e := lifetimeChange(t, a, l, "extend", 0)
			must(t, e)
			probe := pastGrant(t, a)
			switch action {
			case "disconnect":
				_, e = disconnect(testRequest(a, ctx, "editor", nil))
				must(t, e)
			case "reset":
				execSQL(t, a, "UPDATE members SET factor='' WHERE name='editor'")
			case "revoked":
				_, e = lifetimeChange(t, a, l, "revoke", nil)
				must(t, e)
			case "blocked":
				installSettings(t, a, func(s *Settings) {
					p := s.Policies["request"]
					p.Default = "password"
					p.Allowed = []string{"password"}
					s.Policies["request"] = p
				})
			case "disabled":
				a.cfg.Team["editor"] = TeamMember{Disabled: true}
			case "expired":
				probe.err = nas.Expired
			case "denied":
				probe.err = nas.Denied
			case "offline":
				probe.err = nas.Offline
			case "rotated":
				probe.err = nas.Expired
				probe.beforeReturn = func() {
					fresh := a.vault.seal("grant:editor", []byte(toJSON(nas.Grant{User: "editor", ID: "new"})))
					execSQL(t, a, "UPDATE members SET grant_box=$1,valid_until=now()+interval '1 hour' WHERE name='editor'", fresh)
				}
			}
			must(t, a.maintainGrants(ctx))
			if action == "rotated" {
				g, e := a.grant(ctx, "editor")
				if e != nil || g.ID != "new" || probe.closed != 0 {
					t.Fatal("renewal discarded a newer grant")
				}
				return
			}
			if _, e = a.scopedGrant(ctx, l.Owner, &l); e == nil {
				t.Fatal("failed renewal allowed access")
			}
			if action == "offline" {
				probe.err = nil
				must(t, a.maintainGrants(ctx))
				_, e = a.scopedGrant(ctx, l.Owner, &l)
				must(t, e)
			} else if countRows(t, a, "SELECT count(*) FROM members WHERE name='editor' AND grant_box<>''") != 0 {
				t.Fatal("retained invalid session")
			}
		})
	}
}

func TestPermanentDeliveryAfterSecondFactor(t *testing.T) {
	a := integration(t)
	ctx := t.Context()
	l, visitor := createFixture(t, a)
	l, e := lifetimeChange(t, a, l, "extend", 0)
	must(t, e)
	dated, guest := createFixture(t, a)
	probe := pastGrant(t, a)
	probe.err = nas.Expired
	must(t, a.maintainGrants(ctx))
	for _, file := range []string{"pending", "attempted", "denied", "approved", "uncertain"} {
		stage(t, a, l, visitor, file, "test")
		f := processOne(t, a, "pending")
		if f.Reason != "grant_expired" {
			t.Fatal("wrong pending reason")
		}
	}
	execSQL(t, a, `UPDATE files SET retry_at=now()+interval '1 hour',attempted=name IN ('attempted','uncertain'),reason=CASE WHEN name='denied' THEN 'denied' ELSE reason END,
	  approver=CASE WHEN name='approved' THEN 'admin' ELSE '' END,state=CASE WHEN name='uncertain' THEN 'uncertain' ELSE state END WHERE link=$1`, l.ID)
	stage(t, a, dated, guest, "dated", "file")
	processOne(t, a, "pending")
	probe.err = nil
	challenge := ticket()
	key := sha(challenge)
	payload := a.vault.seal("entry:"+key, []byte(toJSON(entry{Grant: nas.Grant{User: "editor", ID: id()}})))
	execSQL(t, a, `INSERT INTO enrollment(id,name,payload,expires) VALUES($1,'editor',$2,now()+interval '5 minutes')`, key, payload)
	otp, e := totp.GenerateCode("JBSWY3DPEHPK3PXP", time.Now())
	must(t, e)
	auth := func(code string) error {
		_, e := factor(testRequest(a, ctx, "", obj{"challenge": challenge, "code": code}))
		return e
	}
	if auth("bad") == nil || countRows(t, a, "SELECT count(*) FROM files WHERE state='verifying'") != 0 {
		t.Fatal("resumed before 2FA")
	}
	must(t, auth(otp))
	if countRows(t, a, "SELECT count(*) FROM files WHERE state='verifying'") != 1 {
		t.Fatal("expected a single eligible file")
	}
	if f := processOne(t, a, "saved"); f.Name != "pending" {
		t.Fatal("wrong file resumed")
	}
}

func TestInviteWithoutExpiry(t *testing.T) {
	a := app{cfg: fixtureConfig(t)}
	must(t, a.loadLang())
	for lang, want := range map[string]string{"ca": "Sense caducitat", "en": "No expiry"} {
		msg := Message{Language: lang, Kind: "invite", Brand: defaults(a.cfg).Brand, URL: "https://example.org/l/"}
		out := a.render(msg)
		if !strings.Contains(out.Text, want) || !strings.Contains(out.HTML, want) {
			t.Fatal("missing expiry in invitation")
		}
	}
}
