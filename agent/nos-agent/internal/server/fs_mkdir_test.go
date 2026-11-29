package server

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

// /v1/fs/mkdir makes pool mount points only (it made any folder as root).
func TestFSMkdirOnlyMakesPoolMountPoints(t *testing.T) {
	for _, p := range []string{"/", "/etc/cron.d", "/root/.ssh", "/usr/lib/systemd/system/x", "/srv/../etc/x", "/mnt", "relative/x", ""} {
		rec := httptest.NewRecorder()
		handleFSMkdir(rec, httptest.NewRequest(http.MethodPost, "/v1/fs/mkdir", bytes.NewBufferString(`{"path":"`+p+`"}`)))
		if rec.Code != http.StatusBadRequest {
			t.Errorf("%q: status %d, want 400", p, rec.Code)
		}
	}
}

func TestNoSymlinkOnPath(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "real"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("/etc", filepath.Join(dir, "link")); err != nil {
		t.Fatal(err)
	}
	if err := noSymlinkOnPath(filepath.Join(dir, "real", "new", "deeper")); err != nil {
		t.Errorf("a plain path refused: %v", err)
	}
	if err := noSymlinkOnPath(filepath.Join(dir, "link", "cron.d")); err == nil {
		t.Error("a path through a symbolic link accepted")
	}
}
