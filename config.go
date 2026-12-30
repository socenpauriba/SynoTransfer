package main

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/mail"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"golang.org/x/crypto/argon2"
	"synotransfer/internal/nas"
)

const chunkSize int64 = 4 << 20
const version = "0.1.0-beta.1"
const maxSize int64 = 8 << 40

var idPattern = regexp.MustCompile(`^[0-9a-f]{32}$`)
var userPattern = regexp.MustCompile(`^[[:alnum:]][.a-zA-Z0-9_@-]{0,80}$`)
var localePattern = regexp.MustCompile(`^[a-z]{2,3}(-[A-Z]{2})?$`)

type TeamMember struct {
	Admin       bool   `json:"admin"`
	Email       string `json:"email"`
	Publish     bool   `json:"publish"`
	Disabled    bool   `json:"disabled"`
	SandboxHash string `json:"sandboxHash,omitempty"`
}
type Config struct {
	Mode           string                `json:"mode"`
	Private        string                `json:"private"`
	Public         string                `json:"public"`
	PanelURL       string                `json:"panelURL,omitempty"`
	PublicURL      string                `json:"publicURL"`
	TrustedProxies []string              `json:"trustedProxies,omitempty"`
	SourceURL      string                `json:"sourceURL"`
	DatabaseFile   string                `json:"databaseFile"`
	MasterKeyFile  string                `json:"masterKeyFile"`
	Staging        string                `json:"staging"`
	MinFree        int64                 `json:"minFree"`
	Capacity       int64                 `json:"capacity"`
	Workers        int                   `json:"workers"`
	Simultaneous   int                   `json:"simultaneous"`
	GrantHours     int                   `json:"grantHours"`
	Team           map[string]TeamMember `json:"team"`
	NAS            struct {
		Host           string           `json:"host"`
		IP             string           `json:"ip"`
		Port           int              `json:"port"`
		Service        string           `json:"service"`
		PasswordFile   string           `json:"passwordFile"`
		Roots          []string         `json:"roots"`
		Inbox          string           `json:"inbox"`
		SharedInbox    bool             `json:"sharedInbox,omitempty"`
		DiscoverShares bool             `json:"discoverShares,omitempty"`
		Directory      *DirectoryConfig `json:"directory,omitempty"`
	} `json:"nas"`
	SandboxDir string                       `json:"sandboxDir"`
	SandboxACL map[string]map[string]string `json:"sandboxACL"`
	Mail       MailConfig                   `json:"mail"`
	VirusTotal *VirusTotalConfig            `json:"virusTotal,omitempty"`
}
type VirusTotalConfig struct {
	KeyFile string `json:"keyFile"`
}
type MailConfig struct {
	From string `json:"from"`
	SMTP struct {
		Host         string `json:"host"`
		Port         int    `json:"port"`
		User         string `json:"user"`
		PasswordFile string `json:"passwordFile"`
		TLS          string `json:"tls"`
	} `json:"smtp"`
	SES struct {
		Region          string `json:"region"`
		CredentialsFile string `json:"credentialsFile"`
	} `json:"ses"`
}

func loopback(s string) bool {
	h, _, e := net.SplitHostPort(s)
	return e == nil && net.ParseIP(h).IsLoopback()
}
func origin(u, addr string) bool {
	p, e := url.Parse(u)
	if e != nil || p.User != nil || p.Host == "" || p.Scheme+"://"+p.Host != u {
		return false
	}
	return p.Scheme == "https" || (p.Scheme == "http" && loopback(p.Host) && p.Host == addr)
}
func readConfig(file string) (Config, error) {
	var c Config
	f, err := os.Open(file)
	if err != nil {
		return c, err
	}
	defer f.Close()
	d := json.NewDecoder(io.LimitReader(f, 2<<20))
	d.DisallowUnknownFields()
	if err = d.Decode(&c); err != nil || d.Decode(new(any)) != io.EOF {
		return c, errors.New("invalid_config")
	}
	return c, c.validate()
}

// Omitting panelURL selects the single listener. Existing two-host profiles
// keep their separate routers, session paths and private dashboard.
func (c Config) singleDomain() bool { return c.PanelURL == "" }
func (c Config) panelOrigin() string {
	if c.singleDomain() {
		return c.PublicURL
	}
	return c.PanelURL
}
func (c *Config) validate() error {
	if !origin(c.panelOrigin(), c.Private) || c.Private == c.Public {
		return errors.New("invalid_origins")
	}
	if !c.singleDomain() {
		if !origin(c.PublicURL, c.Public) || c.PanelURL == c.PublicURL {
			return errors.New("invalid_origins")
		}
		a, _ := url.Parse(c.PanelURL)
		b, _ := url.Parse(c.PublicURL)
		if strings.EqualFold(strings.TrimSuffix(a.Hostname(), "."), strings.TrimSuffix(b.Hostname(), ".")) && !(a.Scheme == "http" && b.Scheme == "http" && loopback(c.Private) && loopback(c.Public)) {
			return errors.New("separate_hosts_required")
		}
	}
	for _, host := range c.TrustedProxies {
		ip := net.ParseIP(host)
		if ip == nil || !(ip.IsLoopback() || ip.IsPrivate()) {
			return errors.New("invalid_proxy")
		}
	}
	if c.SourceURL != "" {
		u, e := url.Parse(c.SourceURL)
		if e != nil || u.Scheme != "https" || u.Host == "" || u.User != nil {
			return errors.New("invalid_source")
		}
	}
	if c.Workers < 1 || c.Workers > 8 || c.Simultaneous < 1 || c.Simultaneous > 32 || c.Capacity < chunkSize || c.Capacity > 1<<52 || c.MinFree < 16<<20 || c.MinFree > 1<<52 || c.GrantHours < 1 || c.GrantHours > 720 {
		return errors.New("invalid_limits")
	}
	if !filepath.IsAbs(c.Staging) || filepath.Clean(c.Staging) != c.Staging || c.Staging == "/" || c.MasterKeyFile == "" || c.DatabaseFile == "" {
		return errors.New("invalid_paths")
	}
	if c.VirusTotal != nil && c.VirusTotal.KeyFile == "" {
		return errors.New("invalid_virustotal")
	}
	if c.Mode != "synology" && c.Mode != "sandbox" {
		return errors.New("invalid_backend")
	}
	if d := c.NAS.Directory; d != nil && (c.Mode != "synology" || !d.valid(c.NAS.PasswordFile)) {
		return errors.New("invalid_directory")
	}
	if c.Mode == "sandbox" && (!loopback(c.Private) || !loopback(c.Public) || !filepath.IsAbs(c.SandboxDir) || filepath.Clean(c.SandboxDir) == "/" || overlap(c.Staging, c.SandboxDir)) {
		return errors.New("sandbox_local_only")
	}
	if c.Mode == "synology" {
		if c.NAS.PasswordFile == "" || len(c.NAS.Roots) > 100 {
			return errors.New("invalid_nas")
		}
		if _, e := nas.NewSynology(c.NAS.Host, c.NAS.IP, c.NAS.Port, c.NAS.Roots); e != nil {
			return errors.New("invalid_nas")
		}
	}
	if !nas.Allowed(c.NAS.Inbox, c.NAS.Roots) || !userPattern.MatchString(c.NAS.Service) {
		return errors.New("invalid_nas")
	}
	for _, p := range c.NAS.Roots {
		if !nas.Valid(p) {
			return errors.New("invalid_roots")
		}
	}
	admin := false
	seen := map[string]bool{}
	for name, m := range c.Team {
		if seen[directoryKey(name)] || !c.validLoginName(name) || strings.EqualFold(name, c.NAS.Service) || m.Email != "" && !validEmail(m.Email) ||
			(c.Mode == "synology" && m.SandboxHash != "") {
			return errors.New("invalid_team")
		}
		seen[directoryKey(name)] = true
		if m.Admin && !m.Disabled && (c.NAS.Directory == nil || !c.excludedName(name)) {
			admin = true
		}
	}
	if !admin {
		return errors.New("no_admin")
	}
	return nil
}
func (c Config) validLoginName(name string) bool {
	if c.NAS.Directory != nil {
		return directoryName(name)
	}
	return userPattern.MatchString(name)
}
func overlap(a, b string) bool {
	a = filepath.Clean(a) + "/"
	b = filepath.Clean(b) + "/"
	return strings.HasPrefix(a, b) || strings.HasPrefix(b, a)
}
func validEmail(s string) bool {
	v, e := mail.ParseAddress(s)
	return e == nil && v.Address == s && len(s) <= 254 && !strings.ContainsAny(s, "\r\n")
}
func readSecret(file string) (string, error) {
	info, err := os.Stat(file)
	if err != nil || !info.Mode().IsRegular() || info.Size() > 16384 {
		return "", errors.New("secret_unavailable")
	}
	b, err := os.ReadFile(file)
	if err != nil {
		return "", errors.New("secret_unavailable")
	}
	s := strings.TrimSuffix(strings.TrimSuffix(string(b), "\n"), "\r")
	if s == "" || strings.ContainsAny(s, "\r\n\x00") {
		return "", errors.New("invalid_secret")
	}
	return s, nil
}
func random(n int) []byte {
	b := make([]byte, n)
	if _, err := io.ReadFull(rand.Reader, b); err != nil {
		panic(err)
	}
	return b
}
func id() string          { return hex.EncodeToString(random(16)) }
func ticket() string      { return base64.RawURLEncoding.EncodeToString(random(32)) }
func sha(s string) string { v := sha256.Sum256([]byte(s)); return hex.EncodeToString(v[:]) }
func signed(key []byte, s string) string {
	m := hmac.New(sha256.New, key)
	m.Write([]byte(s))
	return base64.RawURLEncoding.EncodeToString(m.Sum(nil))
}
func equal(a, b string) bool { return hmac.Equal([]byte(a), []byte(b)) }

type vault struct {
	aead    cipher.AEAD
	signing []byte
}

func newVault(s string) (vault, error) {
	raw, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil || len(raw) != 32 {
		return vault{}, errors.New("invalid_master_key")
	}
	enc := sha256.Sum256(append([]byte("synotransfer/aead/v1/"), raw...))
	block, e := aes.NewCipher(enc[:])
	if e != nil {
		return vault{}, e
	}
	a, e := cipher.NewGCMWithRandomNonce(block)
	return vault{aead: a, signing: []byte(signed(raw, "synotransfer/link/v1"))}, e
}
func (v vault) seal(kind string, src []byte) string {
	return base64.RawURLEncoding.EncodeToString(v.aead.Seal(nil, nil, src, []byte(kind)))
}
func (v vault) open(kind, s string) ([]byte, error) {
	b, e := base64.RawURLEncoding.DecodeString(s)
	if e != nil {
		return nil, e
	}
	return v.aead.Open(nil, nil, b, []byte(kind))
}
func passwordHash(password string) string {
	salt := random(16)
	key := argon2.IDKey([]byte(password), salt, 3, 32768, 2, 32)
	return "a2id-1:" + hex.EncodeToString(salt) + ":" + hex.EncodeToString(key)
}
func matches(hash, password string) bool {
	parts := strings.Split(hash, ":")
	if len(parts) != 3 || parts[0] != "a2id-1" || len(password) > 512 {
		return false
	}
	salt, e := hex.DecodeString(parts[1])
	if e != nil || len(salt) != 16 {
		return false
	}
	k := argon2.IDKey([]byte(password), salt, 3, 32768, 2, 32)
	return equal(hex.EncodeToString(k), parts[2])
}
func toJSON(v any) string {
	b, e := json.Marshal(v)
	if e != nil {
		panic(e)
	}
	return string(b)
}
func now() time.Time         { return time.Now().UTC() }
func decimal(n int64) string { return strconv.FormatInt(n, 10) }
func (c Config) backendID() string {
	return sha(fmt.Sprintf("%s|%s|%s|%d|%s|%s", c.Mode, c.NAS.Host, c.NAS.IP, c.NAS.Port, c.NAS.Service, c.SandboxDir))
}
