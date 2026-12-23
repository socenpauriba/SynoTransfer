// Package nas contains the only adapters allowed to touch permanent documents.
package nas

import (
	"context"
	"errors"
	"golang.org/x/text/unicode/norm"
	"io"
	"path"
	"strings"
	"unicode"
	"unicode/utf8"
)

var (
	Denied   = errors.New("access_denied")
	Missing  = errors.New("missing")
	Conflict = errors.New("conflict")
	Offline  = errors.New("unavailable")
	Expired  = errors.New("grant_expired")
	Invalid  = errors.New("invalid_path")
	Changed  = errors.New("changed")
	OTP      = errors.New("nas_otp")
)

type Grant struct {
	User      string
	ID        string
	Token     string
	readRoots []string
}

// WithReadRoots scopes a copy of the session to extra reads for this operation.
// The roots never enter the stored grant or the connector's write allowlist.
func (g Grant) WithReadRoots(roots []string) Grant {
	g.readRoots = roots
	return g
}

type Node struct {
	Name     string `json:"name"`
	Path     string `json:"path"`
	Dir      bool   `json:"dir"`
	Read     bool   `json:"read"`
	Write    bool   `json:"write"`
	Size     int64  `json:"size"`
	Modified int64  `json:"modified"`
	Identity string `json:"identity"`
	Revision string `json:"revision"`
}
type Storage interface {
	Login(ctx context.Context, user, password, otp string) (Grant, error)
	Validate(context.Context, Grant) error
	Logout(context.Context, Grant) error
	Stat(context.Context, Grant, string) (Node, error)
	List(context.Context, Grant, string, int, int) ([]Node, int, error)
	CanCreate(context.Context, Grant, string, string) error
	Mkdir(context.Context, Grant, string, string) (Node, error)
	Put(context.Context, Grant, string, string, io.Reader, int64) error
	Open(context.Context, Grant, string, int64, int64, int64) (io.ReadCloser, error)
}

// Every adapter rejects non-canonical and reserved paths, including nested upload names.
func Component(s string) bool {
	if s == "" || len(s) > 240 || s == "." || s == ".." || !utf8.ValidString(s) || !norm.NFC.IsNormalString(s) ||
		strings.TrimSpace(s) != s || strings.HasSuffix(s, ".") || strings.ContainsAny(s, "/\\:*?\"<>|") ||
		strings.IndexFunc(s, func(r rune) bool { return unicode.IsControl(r) || unicode.In(r, unicode.Cf) }) >= 0 {
		return false
	}
	switch strings.ToLower(s) {
	case "@eadir", "#recycle", "#snapshot", ".snapshot", ".ds_store", "@tmp", "@sharesnap":
		return false
	}
	return true
}
func Relative(p string) bool {
	if len(p) > 2048 || strings.Count(p, "/") > 32 {
		return false
	}
	for _, part := range strings.Split(p, "/") {
		if !Component(part) {
			return false
		}
	}
	return true
}
func Valid(p string) bool { return strings.HasPrefix(p, "/") && Relative(p[1:]) }
func Inside(p, root string) bool {
	return Valid(root) && Valid(p) && (p == root || strings.HasPrefix(p, root+"/"))
}
func Allowed(p string, roots []string) bool {
	for _, r := range roots {
		if Inside(p, r) {
			return true
		}
	}
	return false
}

// A configured path such as /Studio/Inbox must never make the rest of
// /Studio accessible through discovery, even when DSM returns a case alias.
func EligibleShare(p string, configured []string) bool {
	if !Valid(p) || strings.Count(p, "/") != 1 || strings.HasPrefix(p, "/@") || strings.HasPrefix(p, "/#") {
		return false
	}
	for _, reserved := range []string{"/docker", "/home", "/homes"} {
		if strings.EqualFold(p, reserved) {
			return false
		}
	}
	for _, root := range configured {
		first, _, _ := strings.Cut(strings.TrimPrefix(root, "/"), "/")
		if strings.EqualFold(p, "/"+first) {
			return false
		}
	}
	return true
}
func Child(folder, name string) (string, error) {
	if !Valid(folder) || !Component(name) {
		return "", Invalid
	}
	p := path.Join(folder, name)
	if !Valid(p) {
		return "", Invalid
	}
	return p, nil
}
