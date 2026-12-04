package app

import (
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/rs/zerolog"
	"nos/clients/sync-core/config"
	"nos/clients/sync-core/db"
)

func testApp(t *testing.T) *App {
	t.Helper()
	tmp := t.TempDir()
	for _, k := range []string{"XDG_DATA_HOME", "HOME", "LOCALAPPDATA", "USERPROFILE"} {
		t.Setenv(k, tmp)
	}
	cfg, err := config.LoadFrom(filepath.Join(tmp, "c.json"))
	if err != nil {
		t.Fatal(err)
	}
	a := New(zerolog.Nop())
	a.cfg = cfg
	return a
}

// Choosing folders keeps what newly comes in to be brought down; going
// back to all of it brings the whole share (F-13).
func TestSetShareFolders(t *testing.T) {
	a := testApp(t)
	if err := a.SetShareFolders("s", []string{"/Photos/", "Docs/Work"}); err != nil {
		t.Fatal(err)
	}
	if got := a.cfg.GetSelection("s"); !reflect.DeepEqual(got, []string{"Docs/Work", "Photos"}) {
		t.Fatalf("chosen: %v", got)
	}
	if got := a.cfg.GetResync("s"); len(got) != 0 {
		t.Fatalf("from all to some brings nothing: %v", got)
	}
	if err := a.SetShareFolders("s", []string{"Docs", "Photos"}); err != nil {
		t.Fatal(err)
	}
	if got := a.cfg.GetResync("s"); !reflect.DeepEqual(got, []string{"Docs"}) {
		t.Fatalf("to bring down: %v", got)
	}
	if err := a.SetShareFolders("s", nil); err != nil {
		t.Fatal(err)
	}
	if got := a.cfg.GetResync("s"); !reflect.DeepEqual(got, []string{"Docs", ""}) {
		t.Fatalf("all of it: %v", got)
	}
}

// A share turned off is forgotten (nothing deleted later on either side);
// turned on again, it comes down whole.
func TestShareOffForgets(t *testing.T) {
	a := testApp(t)
	database, err := db.Open()
	if err != nil {
		t.Fatal(err)
	}
	if err := database.UpsertFile(&db.FileEntry{ShareID: "s", Path: "a.txt", Type: "file", SyncStatus: "synced", ModTime: time.Now(), LastSyncAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
	_ = database.Close()
	changed, err := a.setSharesOff([]ShareToggle{{ID: "s", Off: true}})
	if err != nil || !changed || !a.cfg.ShareOff("s") {
		t.Fatalf("off: %v %v", changed, err)
	}
	database, _ = db.Open()
	defer database.Close()
	if e, _ := database.GetFile("s", "a.txt"); e != nil {
		t.Fatal("the share's entries stayed")
	}
	if changed, _ := a.setSharesOff([]ShareToggle{{ID: "s", Off: true}}); changed {
		t.Fatal("no change reported as one")
	}
	if _, err := a.setSharesOff([]ShareToggle{{ID: "s", Off: false}}); err != nil || a.cfg.ShareOff("s") || !reflect.DeepEqual(a.cfg.GetResync("s"), []string{""}) {
		t.Fatalf("on again: %v %v", a.cfg.GetResync("s"), err)
	}
}
