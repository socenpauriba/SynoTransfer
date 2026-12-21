// Command source creates a reproducible corresponding-source archive. The
// Docker build and this command use the same explicit allowlist. Neither
// enumerates untracked files, private profiles, home directories or Git data.
package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

const output = "synotransfer-source.tar.gz"

func main() {
	if err := makeSource(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
func makeSource() error {
	raw, e := os.ReadFile(".dockerignore")
	if e != nil {
		return e
	}
	names, e := allowlist(string(raw))
	if e != nil {
		return e
	}
	temp, e := os.CreateTemp(".", ".st-source-*")
	if e != nil {
		return e
	}
	defer func() { temp.Close(); os.Remove(temp.Name()) }()
	digest := sha256.New()
	archive := gzip.NewWriter(io.MultiWriter(temp, digest))
	tarball := tar.NewWriter(archive)
	for _, file := range names {
		if err := addFile(tarball, file); err != nil {
			return err
		}
	}
	if e = tarball.Close(); e != nil {
		return e
	}
	if e = archive.Close(); e != nil {
		return e
	}
	if e = temp.Chmod(0644); e != nil {
		return e
	}
	if e = temp.Sync(); e != nil {
		return e
	}
	if e = temp.Close(); e != nil {
		return e
	}
	if e = os.Rename(temp.Name(), output); e != nil {
		return e
	}
	fmt.Printf("%x  %s (%d)\n", digest.Sum(nil), output, len(names))
	return nil
}

var namePattern = regexp.MustCompile(`^[a-zA-Z0-9._/-]+$`)

func allowlist(raw string) ([]string, error) {
	var entries []string
	deny := false
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if !deny && line == "**" {
			deny = true
			continue
		}
		p, ok := strings.CutPrefix(line, "!")
		if !deny || !ok || !fs.ValidPath(p) || !namePattern.MatchString(p) || !allowed(p) {
			return nil, errors.New("invalid source allowlist")
		}
		entries = append(entries, p)
	}
	if len(entries) == 0 || !slices.IsSorted(entries) || len(slices.Compact(entries)) != len(entries) {
		return nil, errors.New("sort the source allowlist and remove duplicates")
	}
	for _, p := range []string{"main.go", "go.mod", "go.sum", "LICENSE", "README.md", "Dockerfile", ".dockerignore", "cmd/source/main.go", "compose.yaml"} {
		if !slices.Contains(entries, p) {
			return nil, fmt.Errorf("missing %s", p)
		}
	}
	return entries, nil
}
func allowed(p string) bool {
	if strings.Contains(p, ".local.") || strings.Contains(p, "..") {
		return false
	}
	switch p {
	case "docs/cover-en.png", "docs/cover-ca.png", ".dockerignore", ".gitignore", ".gitattributes", ".github/dependabot.yml", ".github/workflows/test.yml", "Dockerfile", "Makefile", "LICENSE", "go.mod", "go.sum", "compose.yaml", "scripts/compose":
		return true
	}
	if !strings.Contains(p, "/") {
		return filepath.Ext(p) == ".go" || filepath.Ext(p) == ".md"
	}
	folder, _, _ := strings.Cut(p, "/")
	return slices.Contains([]string{"cmd", "deploy", "docs", "internal", "lab", "licenses", "locales", "migrations", "scripts", "tests", "web"}, folder) &&
		slices.Contains([]string{".go", ".json", ".md", ".svg", ".html", ".css", ".js", ".cjs", ".py", ".sql", ".txt", ".sh", ".woff2", ".conf", ".yml"}, filepath.Ext(p))
}
func addFile(tw *tar.Writer, p string) error {
	for parent := filepath.Dir(p); parent != "."; parent = filepath.Dir(parent) {
		fi, err := os.Lstat(parent)
		if err != nil || !fi.IsDir() {
			return fmt.Errorf("unsafe source directory for %s", p)
		}
	}
	info, e := os.Lstat(p)
	if e != nil || !info.Mode().IsRegular() || info.Size() > 4<<20 {
		return fmt.Errorf("missing or unsafe source file %s", p)
	}
	data, e := os.ReadFile(p)
	if e != nil {
		return e
	}
	if !strings.HasSuffix(p, ".woff2") && (bytes.Contains(data, []byte("-----BEGIN "+"PRIVATE KEY-----")) || bytes.Contains(data, []byte("-----BEGIN "+"RSA PRIVATE KEY-----"))) {
		return fmt.Errorf("private material in %s", p)
	}
	mode := int64(0644)
	if p == "scripts/compose" || strings.HasSuffix(p, ".sh") {
		mode = 0755
	}
	h := &tar.Header{Name: "synotransfer/" + p, Size: int64(len(data)), Mode: mode, Typeflag: tar.TypeReg, Format: tar.FormatPAX}
	if e = tw.WriteHeader(h); e != nil {
		return e
	}
	_, e = tw.Write(data)
	return e
}
