package nas

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/text/unicode/norm"
)

type Synology struct {
	endpoint   string
	client     *http.Client
	roots      []string
	shareMu    sync.Mutex
	discovered []string
}

// Use SNI and strict certificate validation with a fixed private address.
// Never follow an API redirect with a session cookie.
func NewSynology(host, ip string, port int, roots []string) (*Synology, error) {
	addr := net.ParseIP(ip)
	if addr == nil || !(addr.IsPrivate() || addr.IsLoopback()) || port < 1 || port > 65535 ||
		!regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9.-]{0,252}$`).MatchString(host) {
		return nil, Invalid
	}
	for _, r := range roots {
		if !Valid(r) {
			return nil, Invalid
		}
	}
	portStr := strconv.Itoa(port)
	d := net.Dialer{Timeout: 8 * time.Second, KeepAlive: 20 * time.Second}
	tr := &http.Transport{
		DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
			return d.DialContext(ctx, network, net.JoinHostPort(ip, portStr))
		},
		TLSClientConfig:     &tls.Config{ServerName: host, MinVersion: tls.VersionTLS12},
		TLSHandshakeTimeout: 10 * time.Second, ResponseHeaderTimeout: 100 * time.Second,
		IdleConnTimeout: 45 * time.Second, MaxIdleConnsPerHost: 6, MaxConnsPerHost: 20, DisableCompression: true,
	}
	return &Synology{endpoint: "https://" + net.JoinHostPort(host, portStr) + "/webapi/entry.cgi",
		client: &http.Client{Transport: tr, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}, roots: append([]string(nil), roots...)}, nil
}

type parameters map[string]any
type dsmResponse struct {
	Success bool `json:"success"`
	Error   struct {
		Code int `json:"code"`
	} `json:"error"`
	Data json.RawMessage `json:"data"`
}

func apiError(code int) error {
	switch code {
	case 105, 400, 401, 402, 403, 407, 409, 1801, 1802:
		return Denied
	case 106, 107, 119:
		return Expired
	case 408, 1804:
		return Missing
	case 414, 1805:
		return Conflict
	}
	return Offline
}
func args(api, method string, ver int, p parameters) url.Values {
	v := url.Values{"api": {"SYNO." + api}, "version": {strconv.Itoa(ver)}, "method": {method}}
	for k, x := range p {
		if api == "API.Auth" {
			v.Set(k, x.(string))
		} else {
			b, _ := json.Marshal(x)
			v.Set(k, string(b))
		}
	}
	return v
}
func attach(req *http.Request, g Grant) {
	if g.ID != "" {
		req.AddCookie(&http.Cookie{Name: "id", Value: g.ID})
	}
	if g.Token != "" {
		req.Header.Set("X-SYNO-TOKEN", g.Token)
	}
	req.Header.Set("Accept-Encoding", "identity")
}
func parse(res *http.Response, out any, login bool) error {
	defer res.Body.Close()
	var r dsmResponse
	if res.StatusCode != 200 || json.NewDecoder(io.LimitReader(res.Body, 16<<20)).Decode(&r) != nil {
		return Offline
	}
	if !r.Success {
		if login {
			if r.Error.Code == 403 || r.Error.Code == 404 {
				return OTP
			}
			return Denied
		}
		return apiError(r.Error.Code)
	}
	if out != nil && json.Unmarshal(r.Data, out) != nil {
		return Offline
	}
	return nil
}
func (s *Synology) call(ctx context.Context, g Grant, api, method string, v int, p parameters, out any) error {
	ctx, cancel := context.WithTimeout(ctx, 35*time.Second)
	defer cancel()
	fields := args(api, method, v, p)
	var req *http.Request
	if method == "list" || method == "get" {
		req, _ = http.NewRequestWithContext(ctx, "GET", s.endpoint+"?"+fields.Encode(), nil)
	} else {
		req, _ = http.NewRequestWithContext(ctx, "POST", s.endpoint, strings.NewReader(fields.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	attach(req, g)
	res, err := s.client.Do(req)
	if err != nil {
		return Offline
	}
	if err = parse(res, out, method == "login"); err != nil {
		return err
	}
	if l, ok := out.(*loginResponse); ok {
		for _, c := range res.Cookies() {
			if c.Name == "id" && c.Value != "" {
				l.SID = c.Value
			}
		}
	}
	return nil
}

type loginResponse struct {
	SID   string `json:"sid"`
	Token string `json:"synotoken"`
}

var tokenPattern = regexp.MustCompile(`^[A-Za-z0-9._~+/=-]+$`)

func (s *Synology) Login(ctx context.Context, user, pass, otp string) (Grant, error) {
	var l loginResponse
	p := parameters{"account": user, "passwd": pass, "session": "FileStation", "format": "cookie", "enable_syno_token": "yes"}
	if otp != "" {
		p["otp_code"] = otp
	}
	if err := s.call(ctx, Grant{}, "API.Auth", "login", 6, p, &l); err != nil {
		return Grant{}, err
	}
	if len(l.SID) > 2048 || len(l.Token) > 2048 || !tokenPattern.MatchString(l.SID) || (l.Token != "" && !tokenPattern.MatchString(l.Token)) {
		return Grant{}, Denied
	}
	g := Grant{User: user, ID: l.SID, Token: l.Token}
	if err := s.Validate(ctx, g); err != nil {
		s.Logout(ctx, g)
		return Grant{}, err
	}
	return g, nil
}

// Use the original File Station session. A user promoted to DSM manager
// must not keep an existing authorization through background renewal.
func (s *Synology) Validate(ctx context.Context, g Grant) error {
	if g.ID == "" {
		return Expired
	}
	var info struct {
		Manager *bool `json:"is_manager"`
	}
	if err := s.call(ctx, g, "FileStation.Info", "get", 2, nil, &info); err != nil {
		return err
	}
	if info.Manager == nil || *info.Manager {
		return Denied
	}
	return nil
}
func (s *Synology) Logout(ctx context.Context, g Grant) error {
	if g.ID == "" {
		return nil
	}
	return s.call(ctx, g, "API.Auth", "logout", 6, parameters{"session": "FileStation"}, nil)
}

type synoRow struct {
	Path      string `json:"path"`
	Name      string `json:"name"`
	Directory *bool  `json:"isdir"`
	Code      int    `json:"code"`
	More      struct {
		Size int64 `json:"size"`
		Time struct {
			Birth  int64 `json:"crtime"`
			Change int64 `json:"ctime"`
			Mod    int64 `json:"mtime"`
		} `json:"time"`
		Perm struct {
			ACL struct{ Read, Write, Exec bool } `json:"acl"`
		} `json:"perm"`
		Owner struct {
			UID int64 `json:"uid"`
		} `json:"owner"`
	} `json:"additional"`
}
type listResponse struct {
	Files []synoRow `json:"files"`
	Total int       `json:"total"`
}

func (r synoRow) node(p string) (Node, error) {
	if r.Code != 0 {
		return Node{}, apiError(r.Code)
	}
	if r.Directory == nil || norm.NFC.String(r.Path) != p || !Valid(p) || norm.NFC.String(r.Name) != path.Base(p) {
		return Node{}, Invalid
	}
	a, t := r.More.Perm.ACL, r.More.Time
	if !a.Read || (*r.Directory && !a.Exec) {
		return Node{}, Denied
	}
	if t.Birth <= 0 || r.More.Size < 0 {
		return Node{}, Changed
	}
	identity := fmt.Sprintf("%d-%d", r.More.Owner.UID, t.Birth)
	return Node{Name: path.Base(p), Path: p, Dir: *r.Directory, Read: a.Read, Write: a.Write, Size: r.More.Size, Modified: t.Mod,
		Identity: identity, Revision: fmt.Sprintf("%s-%d-%d-%d", identity, t.Mod, t.Change, r.More.Size)}, nil
}

var additional = []string{"size", "perm", "time", "owner"}

// WritableShares refreshes the optional receive scope from the service
// account. A failed refresh revokes the previous scope. Operations on fixed
// paths do not wait for discovery, even if File Station is slow.
func (s *Synology) WritableShares(ctx context.Context, service Grant) ([]string, error) {
	s.shareMu.Lock()
	defer s.shareMu.Unlock()
	s.discovered = nil
	roots, err := s.listShares(ctx, service, true)
	if err != nil {
		return nil, err
	}
	s.discovered = append([]string(nil), roots...)
	return roots, nil
}

func (s *Synology) ReadableShares(ctx context.Context, service Grant) ([]string, error) {
	return s.listShares(ctx, service, false)
}

func (s *Synology) listShares(ctx context.Context, service Grant, onlyWritable bool) ([]string, error) {
	if service.ID == "" {
		return nil, Denied
	}
	var data struct {
		Shares []synoRow `json:"shares"`
		Total  int       `json:"total"`
	}
	if err := s.call(ctx, service, "FileStation.List", "list_share", 2, parameters{"onlywritable": onlyWritable, "limit": 100, "offset": 0}, &data); err != nil {
		return nil, err
	}
	if data.Shares == nil || data.Total != len(data.Shares) || len(data.Shares) > 100 {
		return nil, Offline
	}
	var roots []string
	for _, row := range data.Shares {
		p := norm.NFC.String(row.Path)
		if row.Code != 0 || row.Directory == nil || !*row.Directory || !EligibleShare(p, s.roots) || p != "/"+norm.NFC.String(row.Name) || Allowed(p, roots) {
			continue
		}
		roots = append(roots, p)
	}
	return roots, nil
}

func (s *Synology) allowed(p string) bool {
	if Allowed(p, s.roots) {
		return true
	}
	s.shareMu.Lock()
	defer s.shareMu.Unlock()
	return Allowed(p, s.discovered)
}

func (s *Synology) canRead(g Grant, p string) bool {
	if len(g.readRoots) > 0 && Allowed(p, g.readRoots) {
		share, _, _ := strings.Cut(p[1:], "/")
		return g.ID != "" && EligibleShare("/"+share, s.roots)
	}
	return s.allowed(p)
}

func (s *Synology) Stat(ctx context.Context, g Grant, p string) (Node, error) {
	if !s.canRead(g, p) {
		return Node{}, Denied
	}
	var data listResponse
	if err := s.call(ctx, g, "FileStation.List", "getinfo", 2, parameters{"path": []string{p}, "additional": additional}, &data); err != nil {
		return Node{}, err
	}
	if len(data.Files) != 1 {
		return Node{}, Offline
	}
	return data.Files[0].node(p)
}

// ReadableNodes checks a page of file permissions without one round trip per
// file. Match by canonical path, never by position in a DSM response.
func (s *Synology) ReadableNodes(ctx context.Context, g Grant, paths []string) (map[string]Node, error) {
	requested := make(map[string]bool, len(paths))
	for _, p := range paths {
		if !s.canRead(g, p) {
			return nil, Denied
		}
		requested[p] = true
	}
	result := make(map[string]Node, len(paths))
	for len(paths) > 0 {
		batch := paths[:min(100, len(paths))]
		paths = paths[len(batch):]
		var data listResponse
		if err := s.call(ctx, g, "FileStation.List", "getinfo", 2, parameters{"path": batch, "additional": additional}, &data); err != nil {
			return nil, err
		}
		if len(data.Files) != len(batch) {
			return nil, Offline
		}
		for _, row := range data.Files {
			p := norm.NFC.String(row.Path)
			if !requested[p] {
				return nil, Invalid
			}
			delete(requested, p)
			n, err := row.node(p)
			if errors.Is(err, Denied) || errors.Is(err, Missing) {
				continue
			}
			if err != nil {
				return nil, err
			}
			result[p] = n
		}
	}
	return result, nil
}

func (s *Synology) List(ctx context.Context, g Grant, p string, offset, limit int) ([]Node, int, error) {
	if !s.canRead(g, p) || offset < 0 || limit < 1 || limit > 1000 {
		return nil, 0, Denied
	}
	var data listResponse
	if err := s.call(ctx, g, "FileStation.List", "list", 2, parameters{"folder_path": p, "additional": additional, "offset": offset, "limit": limit, "sort_by": "name", "sort_direction": "asc"}, &data); err != nil {
		return nil, 0, err
	}
	var nodes []Node
	for _, row := range data.Files {
		cp, e := Child(p, norm.NFC.String(row.Name))
		if e != nil {
			continue
		}
		n, e := row.node(cp)
		if e == nil {
			nodes = append(nodes, n)
		}
	}
	return nodes, data.Total, nil
}
func (s *Synology) CanCreate(ctx context.Context, g Grant, folder, name string) error {
	if !s.allowed(folder) || !Component(name) {
		return Denied
	}
	return s.call(ctx, g, "FileStation.CheckPermission", "write", 3, parameters{"path": folder, "filename": name, "create_only": true}, nil)
}
func (s *Synology) Mkdir(ctx context.Context, g Grant, folder, name string) (Node, error) {
	p, err := Child(folder, name)
	if err != nil || !s.allowed(folder) {
		return Node{}, Denied
	}
	var result struct {
		Folders []synoRow `json:"folders"`
	}
	if err = s.call(ctx, g, "FileStation.CreateFolder", "create", 2, parameters{"folder_path": []string{folder}, "name": []string{name}, "force_parent": false}, &result); err != nil {
		return Node{}, err
	}
	if len(result.Folders) != 1 || norm.NFC.String(result.Folders[0].Path) != p {
		return Node{}, Conflict
	}
	if result.Folders[0].Code != 0 {
		return Node{}, apiError(result.Folders[0].Code)
	}
	return s.Stat(ctx, g, p)
}
func (s *Synology) Put(ctx context.Context, g Grant, folder, name string, src io.Reader, length int64) error {
	if !s.allowed(folder) || !Component(name) || length < 0 {
		return Denied
	}
	if err := s.CanCreate(ctx, g, folder, name); err != nil {
		return err
	}
	// Keep the file last and omit overwrite. Only the envelope lives in memory.
	var b bytes.Buffer
	mw := multipart.NewWriter(&b)
	for _, field := range [][2]string{{"api", "SYNO.FileStation.Upload"}, {"version", "3"}, {"method", "upload"}, {"path", folder}, {"create_parents", "false"}} {
		if err := mw.WriteField(field[0], field[1]); err != nil {
			return err
		}
	}
	if _, err := mw.CreateFormFile("file", name); err != nil {
		return err
	}
	cut := b.Len()
	if err := mw.Close(); err != nil {
		return err
	}
	body := io.MultiReader(bytes.NewReader(b.Bytes()[:cut]), io.LimitReader(src, length), bytes.NewReader(b.Bytes()[cut:]))
	req, err := http.NewRequestWithContext(ctx, "POST", s.endpoint, body)
	if err != nil {
		return Offline
	}
	req.ContentLength = int64(b.Len()) + length
	req.Header.Set("Content-Type", mw.FormDataContentType())
	attach(req, g)
	res, err := s.client.Do(req)
	if err != nil {
		return Offline
	}
	return parse(res, nil, false)
}
func (s *Synology) Open(ctx context.Context, g Grant, p string, offset, length, total int64) (io.ReadCloser, error) {
	if !s.canRead(g, p) || offset < 0 || length < 0 || offset > total || length > total-offset {
		return nil, Denied
	}
	q := args("FileStation.Download", "download", 2, parameters{"path": []string{p}, "mode": "download"})
	req, err := http.NewRequestWithContext(ctx, "GET", s.endpoint+"?"+q.Encode(), nil)
	if err != nil {
		return nil, Invalid
	}
	attach(req, g)
	partial := offset != 0 || length != total
	if partial {
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", offset, offset+length-1))
	}
	res, err := s.client.Do(req)
	if err != nil {
		return nil, Offline
	}
	typ, _, _ := mime.ParseMediaType(res.Header.Get("Content-Type"))
	if typ == "application/json" {
		err = parse(res, nil, false)
		if err == nil {
			err = Offline
		}
		return nil, err
	}
	if (partial && (res.StatusCode != 206 || res.Header.Get("Content-Range") != fmt.Sprintf("bytes %d-%d/%d", offset, offset+length-1, total))) ||
		(!partial && res.StatusCode != 200) || typ != "application/octet-stream" || (res.ContentLength >= 0 && res.ContentLength != length) {
		res.Body.Close()
		return nil, errors.New("invalid_stream")
	}
	return res.Body, nil
}
