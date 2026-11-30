package engine

import (
	"os"
	"path/filepath"
	"testing"

	"nos/clients/sync-core/api"
	"nos/clients/sync-core/config"
)

// On a file system that ignores case (Windows, macOS), a server file whose
// name differs only in case from one already here would be written over it
// (pre-v1 #73). It is not downloaded; a conflict says why. (No WebDAV client
// here: a download would panic.)
func TestCaseCollisionIsNotDownloadedOverTheOther(t *testing.T) {
	r := newRemoteDeleteEnv(t)
	r.e.cfg = &config.Config{SyncFolder: filepath.Dir(r.share)}
	readme := r.synced("README.md", "the one here")
	old := otherCaseName
	t.Cleanup(func() { otherCaseName = old })
	otherCaseName = func(localPath string) (string, bool) { // as Windows answers
		if filepath.Base(localPath) == "Readme.md" {
			return "README.md", true
		}
		return "", false
	}
	if err := r.e.processRemoteChange("s", "docs", api.FileChange{Path: "Readme.md", Type: api.ChangeCreate, Hash: sum("the other")}); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(readme); string(b) != "the one here" {
		t.Fatalf("README.md became %q", b)
	}
	conflicts, err := r.e.database.ListConflicts("s")
	if err != nil || len(conflicts) != 1 || conflicts[0].Path != "Readme.md" {
		t.Fatalf("conflicts %+v %v", conflicts, err)
	}
}

// The real check, where the file system ignores case (CI runs it on
// Windows and macOS); on a case-sensitive one there is no collision.
func TestOtherCaseNameOnThisFileSystem(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	name, clash := otherCaseName(filepath.Join(dir, "Readme.md"))
	if _, err := os.Lstat(filepath.Join(dir, "readme.MD")); err != nil {
		if clash {
			t.Fatalf("a case-sensitive file system reported a collision with %q", name)
		}
		t.Skip("this file system tells names apart by case")
	}
	if !clash || name != "README.md" {
		t.Fatalf("collision %v with %q, want README.md", clash, name)
	}
	if _, clash := otherCaseName(filepath.Join(dir, "README.md")); clash {
		t.Fatal("a file collided with itself")
	}
}
