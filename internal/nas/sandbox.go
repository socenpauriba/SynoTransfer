package nas

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"sort"
	"strings"
	"syscall"
)

// Sandbox simulates a separate, local-only NAS for integration tests. Production
// starts only with Synology. This adapter cannot be used with a network listener.
type Sandbox struct {
	Root  *os.Root
	Check func(string, string) bool
	ACL   map[string]map[string]string
}

func (s *Sandbox) Login(_ context.Context, u, p, _ string) (Grant, error) {
	if !s.Check(u, p) {
		return Grant{}, Denied
	}
	var b [24]byte
	rand.Read(b[:])
	return Grant{User: u, ID: hex.EncodeToString(b[:])}, nil
}
func (s *Sandbox) Logout(context.Context, Grant) error { return nil }
func (s *Sandbox) Validate(_ context.Context, g Grant) error {
	if g.ID == "" {
		return Expired
	}
	if _, ok := s.ACL[g.User]; !ok {
		return Denied
	}
	return nil
}

func (s *Sandbox) ReadableShares(ctx context.Context, service Grant) ([]string, error) {
	if err := s.Validate(ctx, service); err != nil {
		return nil, err
	}
	root, err := s.Root.Open(".")
	if err != nil {
		return nil, Offline
	}
	defer root.Close()
	names, err := root.Readdirnames(-1)
	if err != nil {
		return nil, Offline
	}
	sort.Strings(names)
	var roots []string
	for _, name := range names {
		if !EligibleShare("/"+name, nil) {
			continue
		}
		n, err := s.Stat(ctx, service, "/"+name)
		if err == nil && n.Dir && n.Read {
			roots = append(roots, n.Path)
		}
	}
	return roots, nil
}
func (s *Sandbox) permission(g Grant, p string) (string, error) {
	if g.ID == "" || !Valid(p) {
		return "", Denied
	}
	best := -1
	var rights string
	for base, r := range s.ACL[g.User] {
		if Inside(p, base) && len(base) > best {
			best = len(base)
			rights = r
		}
	}
	if rights != "r" && rights != "rw" {
		return "", Denied
	}
	at := ""
	for _, c := range strings.Split(p[1:], "/") {
		at = path.Join(at, c)
		fi, e := s.Root.Lstat(at)
		if e != nil {
			if os.IsNotExist(e) {
				return "", Missing
			}
			return "", Offline
		}
		if fi.Mode()&os.ModeSymlink != 0 || (!fi.IsDir() && !fi.Mode().IsRegular()) {
			return "", Denied
		}
	}
	return rights, nil
}
func (s *Sandbox) Stat(ctx context.Context, g Grant, p string) (Node, error) {
	if ctx.Err() != nil {
		return Node{}, ctx.Err()
	}
	perm, err := s.permission(g, p)
	if err != nil {
		return Node{}, err
	}
	info, err := s.Root.Stat(p[1:])
	if err != nil {
		return Node{}, Offline
	}
	inode, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return Node{}, Offline
	}
	identity := fmt.Sprintf("%d-%d", inode.Dev, inode.Ino)
	return Node{Name: path.Base(p), Path: p, Dir: info.IsDir(), Read: true, Write: perm == "rw", Size: info.Size(), Modified: info.ModTime().Unix(),
		Identity: identity, Revision: fmt.Sprintf("%s-%d-%d", identity, info.ModTime().UnixNano(), info.Size())}, nil
}
func (s *Sandbox) List(ctx context.Context, g Grant, p string, offset, limit int) ([]Node, int, error) {
	n, e := s.Stat(ctx, g, p)
	if e != nil {
		return nil, 0, e
	}
	if !n.Dir || limit <= 0 || offset < 0 {
		return nil, 0, Invalid
	}
	f, e := s.Root.Open(p[1:])
	if e != nil {
		return nil, 0, Offline
	}
	defer f.Close()
	names, e := f.Readdirnames(-1)
	if e != nil {
		return nil, 0, Offline
	}
	sort.Strings(names)
	var out []Node
	for i := offset; i < min(offset+limit, len(names)); i++ {
		child, e := s.Stat(ctx, g, p+"/"+names[i])
		if e == nil {
			out = append(out, child)
		}
	}
	return out, len(names), nil
}
func (s *Sandbox) CanCreate(ctx context.Context, g Grant, p, name string) error {
	cp, e := Child(p, name)
	if e != nil {
		return e
	}
	it, e := s.Stat(ctx, g, p)
	if e != nil {
		return e
	}
	if !it.Dir || !it.Write {
		return Denied
	}
	_, e = s.Root.Lstat(cp[1:])
	if os.IsNotExist(e) {
		return nil
	}
	if e == nil {
		return Conflict
	}
	return Offline
}
func (s *Sandbox) Mkdir(ctx context.Context, g Grant, p, name string) (Node, error) {
	if e := s.CanCreate(ctx, g, p, name); e != nil {
		return Node{}, e
	}
	cp, _ := Child(p, name)
	if e := s.Root.Mkdir(cp[1:], 0700); e != nil {
		return Node{}, Conflict
	}
	return s.Stat(ctx, g, cp)
}
func (s *Sandbox) Put(ctx context.Context, g Grant, p, name string, src io.Reader, n int64) error {
	if err := s.CanCreate(ctx, g, p, name); err != nil {
		return err
	}
	dest, _ := Child(p, name)
	f, e := s.Root.OpenFile(dest[1:], os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		return Conflict
	}
	defer f.Close()
	if _, e = io.CopyN(f, src, n); e != nil {
		return e
	}
	return f.Sync()
}

type section struct {
	io.Reader
	io.Closer
}

func (s *Sandbox) Open(ctx context.Context, g Grant, p string, offset, n, total int64) (io.ReadCloser, error) {
	node, e := s.Stat(ctx, g, p)
	if e != nil {
		return nil, e
	}
	if node.Dir || node.Size != total || offset < 0 || n < 0 || n > total || offset > total-n {
		return nil, Changed
	}
	f, e := s.Root.Open(p[1:])
	if e != nil {
		if errors.Is(e, os.ErrNotExist) {
			return nil, Missing
		}
		return nil, Offline
	}
	return section{io.NewSectionReader(f, offset, n), f}, nil
}
