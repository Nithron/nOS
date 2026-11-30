package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A pairing link or token comes from standard input or a file, not the
// command line where other users see it (pre-v1 #78).
func TestSecretArg(t *testing.T) {
	var warned []string
	warn := func(s string) { warned = append(warned, s) }
	if v, err := secretArg("pair", "-", strings.NewReader("nos://sync?x\nrest"), warn); err != nil || v != "nos://sync?x" {
		t.Fatalf("stdin: %q %v", v, err)
	}
	f := filepath.Join(t.TempDir(), "link")
	_ = os.WriteFile(f, []byte("nos://sync?y\n"), 0o600)
	if v, err := secretArg("pair", "@"+f, nil, warn); err != nil || v != "nos://sync?y" {
		t.Fatalf("file: %q %v", v, err)
	}
	if len(warned) != 0 {
		t.Fatalf("warned for stdin or a file: %v", warned)
	}
	if v, _ := secretArg("token", "nos_dt_z", nil, warn); v != "nos_dt_z" || len(warned) != 1 || !strings.Contains(warned[0], "--token -") {
		t.Fatalf("literal: %q, warnings %v", v, warned)
	}
}
