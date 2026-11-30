package server

import (
	"os"
	"path/filepath"
	"testing"
)

func TestZoneinfoFile(t *testing.T) {
	dir := t.TempDir()
	old := zoneinfoDir
	zoneinfoDir = dir
	t.Cleanup(func() { zoneinfoDir = old })
	for _, f := range []string{"UTC", "Europe/Brussels", "America/Argentina/Buenos_Aires"} {
		p := filepath.Join(dir, filepath.FromSlash(f))
		_ = os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte("TZif"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink("/etc/shadow", filepath.Join(dir, "Evil")); err != nil {
		t.Fatal(err)
	}
	for _, ok := range []string{"UTC", "Europe/Brussels", "America/Argentina/Buenos_Aires"} {
		if _, err := zoneinfoFile(ok); err != nil {
			t.Errorf("%s refused: %v", ok, err)
		}
	}
	for _, bad := range []string{"../../../etc/shadow", "Europe/../../etc/passwd", "/etc/shadow", "Europe", "Evil", "Nowhere/City", "", "Europe/Brussels\n"} {
		if _, err := zoneinfoFile(bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}
