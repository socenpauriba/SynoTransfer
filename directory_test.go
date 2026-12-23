package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/pquerna/otp/totp"
	"synotransfer/internal/nas"
)

func directoryFixture(t *testing.T, a *app) func(...directoryUser) {
	t.Helper()
	file := filepath.Join(t.TempDir(), "dsm-users.json")
	a.cfg.NAS.Directory = &DirectoryConfig{File: file, ExcludeUsers: []string{"robot"}, ExcludeGroups: []string{"infrastructure"}}
	return func(accounts ...directoryUser) {
		t.Helper()
		if accounts == nil {
			accounts = []directoryUser{}
		}
		secretFile(t, file, toJSON(directoryFile{Version: 1, Generated: now(), Users: accounts}))
		a.syncDirectory(t.Context())
		if d := a.directory.Load(); d == nil || d.stamp == "" {
			t.Fatal("valid snapshot not available")
		}
	}
}

func TestDirectoryConfiguration(t *testing.T) {
	b, e := os.ReadFile("deploy/installation.example.json")
	must(t, e)
	var c Config
	must(t, json.Unmarshal(b, &c))
	must(t, c.validate())
	c.NAS.Directory = &DirectoryConfig{File: "/run/synotransfer/dsm-users.json", ExcludeGroups: []string{"Serveis tècnics"}}
	must(t, c.validate())
	for _, path := range []string{"dsm-users.json", "/etc/dsm-users.json", c.NAS.PasswordFile, "/run/synotransfer/../synotransfer/dsm-users.json"} {
		c.NAS.Directory.File = path
		if c.validate() == nil {
			t.Fatal("unsafe location accepted")
		}
	}
	for _, s := range []string{"", " guest", "name\n", "a:b", "../x", "a\\b", "--help", "a\u202eb", "a\x00b", strings.Repeat("x", 130)} {
		if directoryName(s) {
			t.Fatal("invalid directory name accepted")
		}
	}
}

func TestDirectoryKeepsFileStationAndFactor(t *testing.T) {
	a := integration(t)
	ctx := t.Context()
	admit := directoryFixture(t, a)
	account := directoryUser{"Joana Ferré", 1301, "joana@example.invalid", []string{"users", "Equip"}}
	denied := directoryUser{"no-files", 1302, "", []string{"users"}}
	admin := directoryUser{"other", 1303, "elsewhere@example.invalid", []string{"users"}}
	blocked := []directoryUser{
		{"root", 0, "", []string{"users"}}, {"new-admin-name", 1024, "", []string{"users"}}, {"anonymous", 1025, "", []string{"users"}},
		{"internal", 100001, "", []string{"users"}}, {"Guest", 1321, "", []string{"users"}}, {"SERVICE", 1322, "", []string{"users"}},
		{"robot", 1323, "", []string{"users"}}, {"maintainer", 1324, "", []string{"users", "Administrators"}}, {"technical", 1325, "", []string{"Infrastructure"}},
		{"editor", 1326, "", []string{"users"}},
	}
	a.cfg.Team["editor"] = TeamMember{Disabled: true}
	execSQL(t, a, `UPDATE settings SET config=jsonb_set(config,'{language}','"en"')`)
	admit(append([]directoryUser{account, denied, admin}, blocked...)...)
	if info := a.directoryInfo().(obj); info["accounts"] != 3 || info["conflicts"] != 0 || strings.Contains(toJSON(info), "joana") {
		t.Fatal("unexpected directory status")
	}
	if m, ok := a.member("other"); !ok || !m.Admin || m.Email != a.cfg.Team["other"].Email {
		t.Fatal("explicit application role or address lost")
	}
	if m, ok := a.member(account.Name); !ok || m.Admin || !m.Publish || m.Email != account.Email {
		t.Fatal("bad personal role")
	}
	if countRows(t, a, `SELECT count(*) FROM members WHERE name=$1 AND language='en'`, account.Name) != 1 {
		t.Fatal("installation language not applied")
	}
	attempts := 0
	backend := a.store.(*nas.Sandbox)
	backend.Check = func(user, password string) bool { attempts++; return user == account.Name && password == "right" }
	signIn := func(u, p string) (any, error) { return login(testRequest(a, ctx, "", obj{"user": u, "password": p})) }
	for _, u := range blocked {
		if _, ok := a.member(u.Name); ok {
			t.Fatalf("ineligible member %s", u.Name)
		}
		if _, e := signIn(u.Name, "right"); e == nil {
			t.Fatal("excluded account got a challenge")
		}
	}
	if attempts != 0 {
		t.Fatal("attempted to authenticate an excluded user")
	}
	if _, err := signIn(denied.Name, "right"); err == nil || attempts != 1 {
		t.Fatal("File Station denial ignored")
	}
	if _, err := signIn(account.Name, "wrong"); err == nil {
		t.Fatal("wrong password accepted")
	}
	result, err := signIn(account.Name, "right")
	must(t, err)
	entry := result.(obj)
	if entry["enroll"] != true || entry["secret"] != nil || countRows(t, a, "SELECT count(*) FROM sessions") != 0 {
		t.Fatal("missing second factor")
	}
	approval, _, err := issueEnrollment(ctx, a.db, a.vault, account.Name)
	must(t, err)
	setup, err := enroll(testRequest(a, ctx, "", obj{"code": approval, "challenge": entry["challenge"]}))
	must(t, err)
	code, err := totp.GenerateCode(setup.(obj)["secret"].(string), now())
	must(t, err)
	_, err = factor(testRequest(a, ctx, "", obj{"code": code, "challenge": entry["challenge"]}))
	must(t, err)
	profile, err := me(testRequest(a, ctx, account.Name, nil))
	must(t, err)
	if m := profile.(obj); m["email"] != account.Email || m["admin"] != false || m["canPublish"] != true {
		t.Fatal("profile mismatch")
	}
	if countRows(t, a, "SELECT count(*) FROM sessions WHERE name=$1", account.Name) != 1 {
		t.Fatal("session missing")
	}
	pending, err := signIn(account.Name, "right")
	must(t, err)
	account.Groups = append(account.Groups, "administrators")
	admit(admin, account)
	if countRows(t, a, "SELECT count(*) FROM sessions") != 0 || countRows(t, a, "SELECT count(*) FROM enrollment WHERE expires>now()") != 0 {
		t.Fatal("authorization not withdrawn")
	}
	if _, ok := a.member(account.Name); ok {
		t.Fatal("promoted DSM manager still active")
	}
	if _, err := factor(testRequest(a, ctx, "", obj{"code": code, "challenge": pending.(obj)["challenge"]})); err == nil {
		t.Fatal("revoked challenge still active")
	}
	must(t, a.maintainGrants(ctx))
	if countRows(t, a, "SELECT count(*) FROM members WHERE name=$1 AND grant_box<>''", account.Name) != 0 {
		t.Fatal("reusable grant retained")
	}
}

func TestDirectoryIdentityAndUpdates(t *testing.T) {
	a := integration(t)
	if a.directoryInfo() != nil {
		t.Fatal("unexpected directory in manual mode")
	}
	if _, ok := a.member("editor"); !ok {
		t.Fatal("manual mode changed")
	}
	admit := directoryFixture(t, a)
	a.cfg.NAS.Directory.PublishGroups = []string{"editors"}
	person := directoryUser{"anna", 1400, "bad address", []string{"users"}}
	admit(person)
	if m, ok := a.member("anna"); !ok || m.Admin || m.Publish || m.Email != "" {
		t.Fatal("unexpected fallback")
	}
	if _, ok := a.member("other"); ok {
		t.Fatal("missing manual administrator allowed")
	}
	person.Groups = append(person.Groups, "Editors")
	person.Email = "anna@example.invalid"
	admit(person)
	if m, ok := a.member("anna"); !ok || !m.Publish || m.Email != person.Email {
		t.Fatal("group or email not updated")
	}
	execSQL(t, a, "UPDATE members SET factor='old' WHERE name='anna'")
	old := person
	person.UID++
	admit(person)
	if _, ok := a.member("anna"); ok || a.directory.Load().conflicts != 1 {
		t.Fatal("recycled name inherited an account")
	}
	old.Name = "renamed"
	admit(old)
	if _, ok := a.member(old.Name); ok || a.directory.Load().conflicts != 1 {
		t.Fatal("ambiguous UID accepted")
	}
	if countRows(t, a, "SELECT count(*) FROM members WHERE name='anna' AND factor='old' AND directory_uid=1400") != 1 {
		t.Fatal("old member modified")
	}
	delete(a.cfg.Team, "reader")
	admit(directoryUser{"reader", 1660, "", []string{"users"}})
	if _, ok := a.member("reader"); ok {
		t.Fatal("unclaimed historical name rebound")
	}
	admit(directoryUser{"other", 1700, "", []string{"users"}})
	admit(directoryUser{"other", 1701, "", []string{"users"}})
	if _, ok := a.member("other"); ok {
		t.Fatal("manual role inherited by new account")
	}
	admit()
	if len(a.directory.Load().members) != 0 {
		t.Fatal("empty directory should revoke all members")
	}
}

func TestEnrollmentCLIRequiresCurrentAccount(t *testing.T) {
	a := integration(t)
	check := func(who string, active bool) {
		t.Helper()
		if err := a.cfg.checkEnrollmentAccount(t.Context(), a.db, who); (err == nil) != active {
			t.Fatalf("unexpected enrollment eligibility for %s: %v", who, err)
		}
	}
	check("admin", true)
	check("missing", false)
	a.cfg.Team["editor"] = TeamMember{Disabled: true}
	check("editor", false)
	admit := directoryFixture(t, a)
	member := directoryUser{"person", 1575, "", []string{"users"}}
	admin := directoryUser{"other", 1576, "", []string{"users"}}
	admit(member, admin)
	check(member.Name, true)
	check(admin.Name, true)
	check("admin", false)
	_, _, err := issueEnrollment(t.Context(), a.db, a.vault, member.Name)
	must(t, err)
	admit(admin)
	check(member.Name, false)
	if countRows(t, a, "SELECT count(*) FROM members WHERE name=$1 AND enroll_code='' AND enroll_until IS NULL", member.Name) != 1 {
		t.Fatal("account removal retained a pending enrollment")
	}
	member.UID = admin.UID
	secretFile(t, a.cfg.NAS.Directory.File, toJSON(directoryFile{1, now(), []directoryUser{member, admin}}))
	check(admin.Name, false)
	member.UID = 1577
	admit(member, admin)
	check(member.Name, false)
	check(admin.Name, true)
	admin.Groups = []string{"administrators"}
	admit(admin)
	check(admin.Name, false)
	admin.Groups = []string{"users"}
	secretFile(t, a.cfg.NAS.Directory.File, toJSON(directoryFile{1, now().Add(-time.Hour), []directoryUser{admin}}))
	check(admin.Name, false)
}

func TestDirectoryFailsClosed(t *testing.T) {
	a := integration(t)
	admit := directoryFixture(t, a)
	person := directoryUser{"other", 1300, "", []string{"users"}}
	file := a.cfg.NAS.Directory.File
	makeFile := func(at time.Time, users ...directoryUser) string { return toJSON(directoryFile{1, at, users}) }
	valid := makeFile(now(), person)
	same := person
	same.UID++
	same.Name = "OTHER"
	duplicate := person
	duplicate.Name = "else"
	for _, input := range []string{"{}", valid + "{}", strings.Replace(valid, "{", `{"unknown":1,`, 1), makeFile(now().Add(-46*time.Minute), person), makeFile(now().Add(5*time.Minute), person), makeFile(now(), person, same), makeFile(now(), person, duplicate)} {
		if _, _, e := a.cfg.parseDirectory([]byte(input)); e == nil {
			t.Fatal("malformed directory accepted")
		}
	}
	admit(person)
	execSQL(t, a, "INSERT INTO sessions(id,name,expires) VALUES($1,'other',now()+interval '1 hour')", id())
	first := a.directory.Load()
	a.syncDirectory(t.Context())
	if first != a.directory.Load() {
		t.Fatal("unchanged directory imported twice")
	}
	must(t, os.Chmod(file, 0644))
	a.syncDirectory(t.Context())
	if _, ok := a.member(person.Name); ok || countRows(t, a, "SELECT count(*) FROM sessions") != 0 {
		t.Fatal("insecure file accepted")
	}
	must(t, os.Chmod(file, 0600))
	admit(person)
	if _, ok := a.member(person.Name); !ok {
		t.Fatal("sync did not recover")
	}
	must(t, os.Rename(file, file+".other"))
	must(t, os.Symlink(file+".other", file))
	a.syncDirectory(t.Context())
	if _, ok := a.member(person.Name); ok {
		t.Fatal("symlink accepted")
	}
}

func TestDirectoryPreflightDoesNotActivate(t *testing.T) {
	a := integration(t)
	ctx := t.Context()
	directoryFixture(t, a)
	person := directoryUser{"new-account", 1800, "", []string{"users"}}
	admin := directoryUser{"other", 1801, "", []string{"users"}}
	file := a.cfg.NAS.Directory.File
	secretFile(t, file, toJSON(directoryFile{1, now(), []directoryUser{person}}))
	if _, err := a.cfg.checkDirectory(ctx, a.db); err == nil {
		t.Fatal("missing administrator accepted")
	}
	secretFile(t, file, toJSON(directoryFile{1, now(), []directoryUser{person, admin}}))
	result, err := a.cfg.checkDirectory(ctx, a.db)
	must(t, err)
	if result["accounts"] != 2 || result["admins"] != 1 || result["addresses"] != 1 {
		t.Fatal("wrong preview")
	}
	if countRows(t, a, "SELECT count(*) FROM members WHERE directory_uid IS NOT NULL OR name='new-account'") != 0 {
		t.Fatal("preview created accounts")
	}
	if _, ok := a.member("new-account"); ok {
		t.Fatal("preview activated logins")
	}
	execSQL(t, a, "UPDATE members SET directory_uid=2001 WHERE name='other'")
	if _, err := a.cfg.checkDirectory(ctx, a.db); err == nil {
		t.Fatal("conflicting account accepted")
	}
}
