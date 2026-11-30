package config

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// The configuration (with the device's tokens) is written whole or not at
// all: to a new file, then renamed over the old one, 0600 (pre-v1 #78: it
// was written in place, and a crash mid-write left half a file).
func TestSaveIsAtomic(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	cfg, err := LoadFrom(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := cfg.Update(func(c *Config) { c.ServerURL, c.DeviceToken = "https://nas.local", "nos_dt_a" }); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	// Unix permission bits. Windows has none and reports 0666: the file is
	// private by its folder, in the user's own profile.
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Fatalf("config file mode %v, want 0600", info.Mode().Perm())
	}
	if left, _ := filepath.Glob(filepath.Join(dir, ".config.json.*")); len(left) != 0 {
		t.Fatalf("temporary files left: %v", left)
	}
	again, err := LoadFrom(path)
	if err != nil || again.DeviceToken != "nos_dt_a" {
		t.Fatalf("reloaded: %+v %v", again, err)
	}
}

// A configuration that can't be read is kept aside, not written over with
// defaults on the next save (pre-v1 #78: the desktop app fell back to
// defaults, and its next save lost the tokens for good).
func TestUnreadableConfigIsKeptAside(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	if err := os.WriteFile(path, []byte(`{"device_token":"nos_dt_keep", truncated`), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadFrom(path)
	var unreadable *UnreadableError
	if !errors.As(err, &unreadable) || cfg == nil {
		t.Fatalf("err %v, cfg %v", err, cfg)
	}
	b, rerr := os.ReadFile(unreadable.KeptAt)
	if rerr != nil || !strings.Contains(string(b), "nos_dt_keep") {
		t.Fatalf("kept at %q: %q %v", unreadable.KeptAt, b, rerr)
	}
	if err := cfg.Save(); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(unreadable.KeptAt); !strings.Contains(string(b), "nos_dt_keep") {
		t.Fatal("saving the defaults reached the kept file")
	}
}
