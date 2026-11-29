package engine

import (
	"os"
	"path/filepath"
	"sort"
	"testing"
	"time"

	"github.com/rs/zerolog"

	"nos/clients/sync-core/api"
	"nos/clients/sync-core/config"
	"nos/clients/sync-core/db"
	"nos/clients/sync-core/hash"
)

// remoteDeleteEnv: a share folder, its sync database, and helpers to write
// files and record them as synced.
type remoteDeleteEnv struct {
	t     *testing.T
	e     *Engine
	share string
}

func newRemoteDeleteEnv(t *testing.T) remoteDeleteEnv {
	t.Helper()
	dir := t.TempDir()
	database, err := db.OpenPath(filepath.Join(dir, "sync.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { database.Close() })
	share := filepath.Join(dir, "docs")
	return remoteDeleteEnv{t: t, e: &Engine{database: database, logger: zerolog.Nop()}, share: share}
}

func (r remoteDeleteEnv) write(rel, content string) string {
	r.t.Helper()
	p := filepath.Join(r.share, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		r.t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		r.t.Fatal(err)
	}
	return p
}

func (r remoteDeleteEnv) synced(rel, content string) string {
	r.t.Helper()
	p := r.write(rel, content)
	info, _ := os.Stat(p)
	r.e.recordSynced("s", rel, info, hash.BytesHash([]byte(content)))
	return p
}

func (r remoteDeleteEnv) queued() []string {
	r.t.Helper()
	ops, err := r.e.database.DequeueOperations("s", 100)
	if err != nil {
		r.t.Fatal(err)
	}
	var out []string
	for _, op := range ops {
		out = append(out, op.Operation+" "+op.Path)
	}
	sort.Strings(out)
	return out
}

func exists(p string) bool { _, err := os.Lstat(p); return err == nil }

// A file deleted on the server goes here too when it is the version last
// synced; edited here since, it is kept and uploaded again.
func TestRemoteDeleteOfAFile(t *testing.T) {
	r := newRemoteDeleteEnv(t)
	same := r.synced("same.txt", "v1")
	edited := r.synced("edited.txt", "v1")
	r.write("edited.txt", "v2, not uploaded yet")

	if err := r.e.applyRemoteDelete("s", "same.txt", same); err != nil || exists(same) {
		t.Fatalf("unchanged file: exists=%v err=%v", exists(same), err)
	}
	if err := r.e.applyRemoteDelete("s", "edited.txt", edited); err != nil || !exists(edited) {
		t.Fatalf("edited file deleted: exists=%v err=%v", exists(edited), err)
	}
	if got := r.queued(); len(got) != 1 || got[0] != "upload edited.txt" {
		t.Fatalf("queued %v, want the edited file uploaded again", got)
	}
	if entry, _ := r.e.database.GetFile("s", "same.txt"); entry != nil {
		t.Fatalf("the deleted file is still recorded: %+v", entry)
	}
	// Already gone here: nothing to do.
	if err := r.e.applyRemoteDelete("s", "gone.txt", filepath.Join(r.share, "gone.txt")); err != nil {
		t.Fatal(err)
	}
}

// A folder deleted on the server: its synced files go; a file edited here and
// a file new here stay (with their folders) and are uploaded again.
func TestRemoteDeleteOfAFolder(t *testing.T) {
	r := newRemoteDeleteEnv(t)
	r.synced("Projects/a.txt", "a")
	r.synced("Projects/old/b.txt", "b")
	r.synced("Projects/c.txt", "c")
	r.write("Projects/c.txt", "c edited here")
	r.write("Projects/new/draft.txt", "never synced")
	folder := filepath.Join(r.share, "Projects")

	if err := r.e.applyRemoteDelete("s", "Projects", folder); err != nil {
		t.Fatal(err)
	}
	for rel, want := range map[string]bool{
		"Projects/a.txt": false, "Projects/old/b.txt": false, "Projects/old": false,
		"Projects/c.txt": true, "Projects/new/draft.txt": true,
	} {
		if got := exists(filepath.Join(r.share, filepath.FromSlash(rel))); got != want {
			t.Errorf("%s exists=%v, want %v", rel, got, want)
		}
	}
	got := r.queued()
	want := []string{"upload Projects/c.txt", "upload Projects/new/draft.txt"}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("queued %v, want %v", got, want)
	}
}

// Everything in it synced and unchanged: the whole folder goes.
func TestRemoteDeleteOfAnUnchangedFolder(t *testing.T) {
	r := newRemoteDeleteEnv(t)
	r.synced("Old/a.txt", "a")
	r.synced("Old/deep/b.txt", "b")
	folder := filepath.Join(r.share, "Old")
	if err := r.e.applyRemoteDelete("s", "Old", folder); err != nil || exists(folder) {
		t.Fatalf("folder left: exists=%v err=%v", exists(folder), err)
	}
	if got := r.queued(); len(got) != 0 {
		t.Fatalf("queued %v", got)
	}
}

// Through the engine's handling of a server change, as a poll applies it.
func TestRemoteDeleteChangeKeepsLocalEdits(t *testing.T) {
	r := newRemoteDeleteEnv(t)
	cfg, err := config.LoadFrom(filepath.Join(t.TempDir(), "c.json"))
	if err != nil {
		t.Fatal(err)
	}
	_ = cfg.Update(func(c *config.Config) { c.SyncFolder = filepath.Dir(r.share) })
	r.e.cfg = cfg
	edited := r.synced("report.txt", "v1")
	r.write("report.txt", "v2, written here after the last sync")
	if err := r.e.processRemoteChange("s", "docs", api.FileChange{Path: "report.txt", Type: api.ChangeDelete}); err != nil {
		t.Fatal(err)
	}
	if !exists(edited) {
		t.Fatal("a remote delete erased an edit that exists nowhere else")
	}
}

// What the engine changes on disk itself isn't sent back: the watcher's
// events for it are skipped for a few seconds (a remote delete came back as
// a WebDAV DELETE, and every download was uploaded again).
func TestOwnChangesAreNotSentBack(t *testing.T) {
	r := newRemoteDeleteEnv(t)
	cfg, err := config.LoadFrom(filepath.Join(t.TempDir(), "c.json"))
	if err != nil {
		t.Fatal(err)
	}
	_ = cfg.Update(func(c *config.Config) { c.SyncFolder = filepath.Dir(r.share) })
	r.e.cfg = cfg
	r.synced("Old/a.txt", "a")
	if err := r.e.processRemoteChange("s", "docs", api.FileChange{Path: "Old", Type: api.ChangeDelete, IsDir: true}); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"Old", filepath.Join("Old", "a.txt")} {
		if !r.e.isOwnChange("docs", p) {
			t.Errorf("the engine's own delete of %s would be sent back", p)
		}
	}
	for _, p := range []string{"Older.txt", "other/Old", "a.txt"} {
		if r.e.isOwnChange("docs", p) {
			t.Errorf("a user's change to %s would be ignored", p)
		}
	}
	if r.e.isOwnChange("photos", "Old") {
		t.Error("marked in the wrong share")
	}
	// Once the grace period has passed, changes are the user's again.
	r.e.ownChanges.Store("docs\x00Old", time.Now().Add(-time.Second))
	if r.e.isOwnChange("docs", filepath.Join("Old", "a.txt")) {
		t.Error("still ignored after the grace period")
	}
}
