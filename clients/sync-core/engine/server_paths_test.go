package engine

import (
	"os"
	"path/filepath"
	"testing"

	"nos/clients/sync-core/api"
	"nos/clients/sync-core/config"
)

// A path from the server that would land outside the share's folder, or on
// the folder itself, is refused before anything is written, moved or
// deleted (pre-v1 #76: "../" and absolute paths were joined as they came).
// (No WebDAV client here: a download would panic.)
func TestServerPathsStayInTheShare(t *testing.T) {
	r := newRemoteDeleteEnv(t)
	r.e.cfg = &config.Config{SyncFolder: filepath.Dir(r.share)}
	if err := os.MkdirAll(r.share, 0o755); err != nil {
		t.Fatal(err)
	}
	victim := filepath.Join(filepath.Dir(r.share), "victim.txt")
	if err := os.WriteFile(victim, []byte("keep me"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, c := range []api.FileChange{
		{Path: "../victim.txt", Type: api.ChangeDelete},
		{Path: "a/../../victim.txt", Type: api.ChangeDelete},
		{Path: "/etc/passwd", Type: api.ChangeCreate},
		{Path: "", Type: api.ChangeDelete},
		{Path: ".", Type: api.ChangeDelete},
		{Path: "Docs/x.txt", OldPath: "../victim.txt", Type: api.ChangeRename},
		{Path: "../new.txt", OldPath: "Docs/x.txt", Type: api.ChangeRename},
	} {
		if err := r.e.processRemoteChange("s", "docs", c); err == nil {
			t.Errorf("%+v was accepted", c)
		}
	}
	if b, err := os.ReadFile(victim); err != nil || string(b) != "keep me" {
		t.Fatalf("the file outside the share: %q, %v", b, err)
	}
	if _, err := os.Stat(r.share); err != nil {
		t.Fatalf("the share's folder: %v", err)
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(r.share), "new.txt")); err == nil {
		t.Fatal("a rename wrote outside the share")
	}
}

func TestShareLocalPath(t *testing.T) {
	root := filepath.Join(t.TempDir(), "docs")
	for p, ok := range map[string]bool{
		"a.txt": true, "Docs/Reports/a.txt": true, "a..b.txt": true, "..hidden": true,
		"": false, ".": false, "..": false, "../x": false, "a/../../x": false, "/x": false, "a/./../..": false,
	} {
		got, err := shareLocalPath(root, p)
		if (err == nil) != ok {
			t.Errorf("%q: %q, %v", p, got, err)
		}
	}
}
