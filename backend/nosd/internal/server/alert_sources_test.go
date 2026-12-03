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
