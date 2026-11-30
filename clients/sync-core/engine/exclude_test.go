package engine

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"nos/clients/sync-core/api"
	"nos/clients/sync-core/config"
)

// A path the user left out (their own patterns, on top of the share's) is
// left alone both ways: a server change to it isn't downloaded, nor its
// delete applied here (pre-v1 #81: the configured patterns were ignored).
func TestExcludedPathsAreLeftAlone(t *testing.T) {
	r := newRemoteDeleteEnv(t)
	f := &fakeNos{files: map[string]string{"build/out.bin": "from the server"}}
	withServer(t, r, f)
	_ = r.e.cfg.Update(func(c *config.Config) { c.ExcludePatterns = []string{"build"} })
	if err := r.e.processRemoteChange("s", "docs", api.FileChange{Path: "build/out.bin", Type: api.ChangeCreate, Hash: sum("from the server")}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(r.share, "build", "out.bin")); !os.IsNotExist(err) {
		t.Fatalf("an excluded file was downloaded: %v", err)
	}
	kept := r.write("build/local.bin", "mine")
	if err := r.e.processRemoteChange("s", "docs", api.FileChange{Path: "build/local.bin", Type: api.ChangeDelete}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(kept); err != nil {
		t.Fatalf("an excluded file was deleted here: %v", err)
	}
	if !r.e.excluded("s", "a/.git/HEAD") || r.e.excluded("s", "a/readme.md") {
		t.Fatal("the share's default list isn't applied")
	}
}

// A file larger than the share takes isn't sent; the failure says why.
func TestUploadOverTheShareLimit(t *testing.T) {
	r := newRemoteDeleteEnv(t)
	f := &fakeNos{files: map[string]string{}}
	withServer(t, r, f)
	r.e.shares[0].MaxSyncSize = 3
	local := r.write("big.bin", "four")
	err := r.e.uploadFile(context.Background(), "s", "docs", "big.bin", local)
	if !errors.Is(err, errTooLarge) {
		t.Fatalf("upload of 4 bytes, limit 3: %v", err)
	}
	if _, sent := f.files["big.bin"]; sent {
		t.Fatal("the file was sent")
	}
	if got := PlainReason("upload", err.Error()); got != "The file is larger than nOS syncs." {
		t.Fatalf("plain reason %q", got)
	}
}
