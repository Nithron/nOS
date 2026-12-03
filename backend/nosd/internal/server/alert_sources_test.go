package server

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/rs/zerolog"
	"nos/backend/nosd/pkg/alerts"
	"nos/backend/nosd/pkg/backup"
)

// A failed backup opens an alert; the same schedule's next success
// resolves it (F-11).
func TestBackupAlerts(t *testing.T) {
	dir := t.TempDir()
	engine := alerts.NewEngine(zerolog.Nop(), filepath.Join(dir, "alerts"), nil, nil)
	scheduler := backup.NewScheduler(zerolog.Nop(), filepath.Join(dir, "schedules.json"), nil)
	jobs := scheduler.GetJobManager()
	replicator := backup.NewReplicator(zerolog.Nop(), filepath.Join(dir, "dest.json"), filepath.Join(dir, "keys"), jobs)
	h := &BackupHandler{scheduler: scheduler, replicator: replicator}
	jobs.OnDone(backupAlerts(engine, h))

	run := func(id, schedule string, state backup.JobState, err string) {
		j := &backup.BackupJob{ID: id, Type: "snapshot", ScheduleID: schedule, State: backup.JobStateRunning, StartedAt: time.Now()}
		jobs.AddJob(j)
		j.State, j.Error = state, err
		jobs.UpdateJob(j)
	}
	run("a", "nightly", backup.JobStateFailed, "btrfs: no space left on device")
	act := engine.ActiveAlerts()
	if len(act) != 1 || act[0].Kind != alerts.KindBackupFailed || act[0].Key != "schedule:nightly" ||
		act[0].Detail != "btrfs: no space left on device" || act[0].Severity != alerts.SeverityCritical {
		t.Fatalf("after a failure: %+v", act)
	}
	run("b", "weekly", backup.JobStateSucceeded, "")
	if len(engine.ActiveAlerts()) != 1 {
		t.Fatal("another schedule's success resolved it")
	}
	run("c", "nightly", backup.JobStateSucceeded, "")
	if len(engine.ActiveAlerts()) != 0 {
		t.Fatalf("still open: %+v", engine.ActiveAlerts())
	}
}

// Ten failed sign-ins from one address within the window raise an alert
// for it; once the address is quiet for the window, a sweep resolves it.
func TestSigninAlerts(t *testing.T) {
	engine := alerts.NewEngine(zerolog.Nop(), t.TempDir(), nil, nil)
	w := newSigninWatch(engine)
	now := time.Date(2026, 12, 3, 22, 0, 0, 0, time.UTC)
	w.now = func() time.Time { return now }
	for i := 0; i < 9; i++ {
		w.failed("203.0.113.9", "alex")
		now = now.Add(time.Minute)
	}
	w.failed("198.51.100.4", "")
	if len(engine.ActiveAlerts()) != 0 {
		t.Fatal("raised under the count")
	}
	w.failed("203.0.113.9", "admin")
	act := engine.ActiveAlerts()
	if len(act) != 1 || act[0].Key != "203.0.113.9" || act[0].Detail != "10 failed sign-ins in 15 minutes from 203.0.113.9, the last as admin." {
		t.Fatalf("after ten: %+v", act)
	}
	// Quiet for less than the window: still open; for the window: resolved.
	now = now.Add(14 * time.Minute)
	w.sweep()
	if len(engine.ActiveAlerts()) != 1 {
		t.Fatal("resolved too soon")
	}
	now = now.Add(2 * time.Minute)
	w.sweep()
	if len(engine.ActiveAlerts()) != 0 {
		t.Fatalf("not resolved: %+v", engine.ActiveAlerts())
	}
	// Spread out, the old ones fall out of the window: no alert.
	for i := 0; i < 12; i++ {
		now = now.Add(2 * time.Minute)
		w.failed("192.0.2.7", "")
	}
	if len(engine.ActiveAlerts()) != 0 {
		t.Fatalf("slow failures raised one: %+v", engine.ActiveAlerts())
	}
}

func TestUpdateAlerts(t *testing.T) {
	engine := alerts.NewEngine(zerolog.Nop(), t.TempDir(), nil, nil)
	f := updateAlerts(engine)
	f(false, "apt: dpkg was interrupted")
	if a := engine.ActiveAlerts(); len(a) != 1 || a[0].Detail != "apt: dpkg was interrupted" {
		t.Fatalf("%+v", a)
	}
	f(true, "")
	if len(engine.ActiveAlerts()) != 0 {
		t.Fatal("not resolved")
	}
}
