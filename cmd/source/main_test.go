package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestManifest(t *testing.T) {
	raw, e := os.ReadFile(filepath.Join("..", "..", ".dockerignore"))
	if e != nil {
		t.Fatal(e)
	}
	names, e := allowlist(string(raw))
	if e != nil || len(names) < 10 {
		t.Fatal("incomplete manifest", e)
	}
	for _, item := range []string{"private/app/config.local.json", "deploy/../data.go", "web/*.js", "lab/key.pem", "lab/private.local.json", ".git/config", "users/pass.md", "web/memo.log"} {
		if _, e = allowlist(strings.TrimSpace(string(raw)) + "\n!" + item); e == nil {
			t.Errorf("accepted %s", item)
		}
	}
	if _, e = allowlist(strings.TrimPrefix(string(raw), "**")); e == nil {
		t.Fatal("allowlist must default to deny")
	}
}
