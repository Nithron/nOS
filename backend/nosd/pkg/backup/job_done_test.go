package backup

import (
	"testing"

	"github.com/rs/zerolog"
)

// Each job is heard once, when it succeeds or fails (F-11).
func TestJobManagerOnDone(t *testing.T) {
	jm := NewJobManager(zerolog.Nop())
	var heard []JobState
	jm.OnDone(func(j BackupJob) { heard = append(heard, j.State) })
	job := &BackupJob{ID: "j1", Type: "snapshot", State: JobStatePending}
	jm.AddJob(job)
	job.State = JobStateRunning
	jm.UpdateJob(job)
	job.State, job.Error = JobStateFailed, "btrfs: no space left"
	jm.UpdateJob(job)
	jm.UpdateJob(job) // again: heard once
	other := &BackupJob{ID: "j2", Type: "snapshot", State: JobStateRunning}
	jm.AddJob(other)
	other.State = JobStateSucceeded
	jm.UpdateJob(other)
	if len(heard) != 2 || heard[0] != JobStateFailed || heard[1] != JobStateSucceeded {
		t.Fatalf("heard %v", heard)
	}
	canceled := &BackupJob{ID: "j3", State: JobStateRunning}
	jm.AddJob(canceled)
	_ = jm.CancelJob("j3")
	canceled.State = JobStateFailed
	jm.UpdateJob(canceled)
	if len(heard) != 2 {
		t.Fatalf("a canceled job was heard: %v", heard)
	}
}
