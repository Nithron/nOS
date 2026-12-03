package backup

import (
	"path/filepath"
	"testing"

	"github.com/rs/zerolog"
)

// A rollback of a whole share (F-10): the plan is in the order nos-agent
// works, says when the share holds nested subvolumes, and the safety
// snapshot the agent takes is listed and named in the job (one, not two).
func TestRollbackPlanAndSafetySnapshot(t *testing.T) {
	dir := t.TempDir()
	agent := &fakeAgent{}
	s := NewScheduler(zerolog.Nop(), filepath.Join(dir, "schedules.json"), agent)
	job, err := s.CreateSnapshot([]string{"/srv/shares/media"}, "manual")
	if err != nil {
		t.Fatal(err)
	}
	waitJob(t, s.GetJobManager(), job.ID)
	snap := s.ListSnapshots()[0]
	r := NewRestorer(zerolog.Nop(), agent, s.GetJobManager(), s, nil)

	plan, err := r.CreateRestorePlan("local", snap.ID, "full", "/srv/shares/media", false)
	if err != nil {
		t.Fatal(err)
	}
	var order []string
	for _, a := range plan.Actions {
		order = append(order, a.Type)
	}
	if got := fmtList(order); got != "stop_service,stop_service,snapshot,rollback,start_service,start_service" {
		t.Fatalf("actions: %s", got)
	}
	if len(plan.Nested) != 0 {
		t.Fatalf("nested: %v", plan.Nested)
	}

	rj, err := r.ExecuteRestore(plan)
	if err != nil {
		t.Fatal(err)
	}
	done := waitJob(t, s.GetJobManager(), rj.ID)
	if done.State != JobStateSucceeded || done.SafetySnapshot != "20261126-120500-pre-rollback" || done.SafetySnapshotID == "" {
		t.Fatalf("job: %+v", done)
	}
	var listed bool
	for _, sn := range s.ListSnapshots() {
		if sn.ID == done.SafetySnapshotID && sn.Path == "/srv/shares/media/.snapshots/20261126-120500-pre-rollback" {
			listed = true
		}
		if len(sn.Tags) > 0 && sn.Tags[0] == "pre-restore" {
			t.Fatalf("a second safety snapshot: %+v", sn)
		}
	}
	if !listed {
		t.Fatalf("the safety snapshot isn't listed: %+v", s.ListSnapshots())
	}

	agent.nested = []string{"vm-images"}
	plan, err = r.CreateRestorePlan("local", snap.ID, "full", "/srv/shares/media", false)
	if err != nil || fmtList(plan.Nested) != "vm-images" {
		t.Fatalf("nested: %+v %v", plan, err)
	}
}

func fmtList(l []string) string {
	out := ""
	for i, s := range l {
		if i > 0 {
			out += ","
		}
		out += s
	}
	return out
}
