package app

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/rs/zerolog"

	"nos/clients/sync-core/config"
	"nos/clients/sync-core/engine"
)

// isolate points every folder the engine uses at temporary ones.
func isolate(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	for _, k := range []string{"HOME", "XDG_DATA_HOME", "XDG_CONFIG_HOME", "LOCALAPPDATA", "APPDATA", "USERPROFILE"} {
		t.Setenv(k, dir)
	}
}

func waitFor(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for deadline := time.Now().Add(3 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		if ok() {
			return
		}
	}
	t.Fatalf("timed out waiting: %s", what)
}

// The Sync switch starts and stops syncing (pre-v1 #80: it was saved and
// did nothing until a restart). Off, the lists still read; on again, the
// sync starts.
func TestSyncSwitchStartsAndStops(t *testing.T) {
	isolate(t)
	cfg, err := config.LoadFrom(filepath.Join(t.TempDir(), "c.json"))
	if err != nil {
		t.Fatal(err)
	}
	folder := t.TempDir()
	_ = cfg.Update(func(c *config.Config) {
		c.ServerURL, c.DeviceToken, c.SyncFolder, c.SyncEnabled = "https://127.0.0.1:1", "nos_dt_x", folder, true
	})
	a := New(zerolog.Nop())
	a.cfg = cfg
	if err := a.initEngine(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { a.Shutdown(context.Background()) })
	first := a.eng()
	waitFor(t, "the sync to start", func() bool { return first.GetState() != engine.StateStopped })

	off := false
	if err := a.UpdateSettings(SettingsUpdate{SyncEnabled: &off}); err != nil {
		t.Fatal(err)
	}
	second := a.eng()
	if second == first || first.GetState() != engine.StateStopped {
		t.Fatalf("switched off: same engine %v, the first one %v", second == first, first.GetState())
	}
	time.Sleep(200 * time.Millisecond)
	if second.GetState() != engine.StateStopped {
		t.Fatalf("switched off, yet the engine is %v", second.GetState())
	}
	if st := a.GetStatus(); st.State != "off" {
		t.Fatalf("status while off: %q", st.State)
	}
	if _, err := a.GetProblems(); err != nil {
		t.Fatalf("the list while off: %v", err)
	}

	on := true
	if err := a.UpdateSettings(SettingsUpdate{SyncEnabled: &on}); err != nil {
		t.Fatal(err)
	}
	third := a.eng()
	waitFor(t, "the sync to start again", func() bool { return third != second && third.GetState() != engine.StateStopped })
	if second.GetState() != engine.StateStopped {
		t.Fatalf("the stopped engine is %v", second.GetState())
	}
}
