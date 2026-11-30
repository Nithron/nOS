package db

import (
	"testing"
	"time"
)

func claim(t *testing.T, d *Database, share string) []QueueOperation {
	t.Helper()
	ops, err := d.DequeueOperations(share, 100)
	if err != nil {
		t.Fatal(err)
	}
	return ops
}

// An operation leaves the queue when it is done, not when it is taken: one
// taken by a run that stopped (a crash, a power cut) runs again at the next
// start (pre-v1 #68: rows were deleted before processing, so it was lost).
func TestQueueOperationsLeaveOnlyWhenDone(t *testing.T) {
	d := openTestDB(t)
	if err := d.EnqueueOperation("s", "a.txt", "upload", 1); err != nil {
		t.Fatal(err)
	}
	ops := claim(t, d, "s")
	if len(ops) != 1 {
		t.Fatalf("claimed %+v", ops)
	}
	if again := claim(t, d, "s"); len(again) != 0 {
		t.Fatalf("a taken operation was handed out twice: %+v", again)
	}
	// The run stops here; the next start releases what it held.
	if err := d.ReleaseClaims(); err != nil {
		t.Fatal(err)
	}
	ops = claim(t, d, "s")
	if len(ops) != 1 || ops[0].Path != "a.txt" {
		t.Fatalf("after a restart: %+v", ops)
	}
	if err := d.CompleteOperation(ops[0]); err != nil {
		t.Fatal(err)
	}
	_ = d.ReleaseClaims()
	if left := claim(t, d, "s"); len(left) != 0 {
		t.Fatalf("a done operation came back: %+v", left)
	}
}

// A failure is retried a few times, then kept as failed, visible and not
// retried, until the path changes again (pre-v1 #68: it was dropped
// without a trace).
func TestQueueKeepsFailuresVisible(t *testing.T) {
	d := openTestDB(t)
	_ = d.EnqueueOperation("s", "b.txt", "upload", 1)
	for try := 0; try <= 2; try++ {
		ops := claim(t, d, "s")
		if len(ops) != 1 {
			t.Fatalf("try %d: %+v", try, ops)
		}
		retrying, err := d.FailOperation(ops[0], "offline", 2, 0)
		if err != nil {
			t.Fatal(err)
		}
		if retrying != (try < 2) {
			t.Fatalf("try %d: retrying %v", try, retrying)
		}
		time.Sleep(1100 * time.Millisecond) // scheduled_at has second precision
	}
	if ops := claim(t, d, "s"); len(ops) != 0 {
		t.Fatalf("a failed operation was retried again: %+v", ops)
	}
	failed, err := d.FailedOperations("s")
	if err != nil || len(failed) != 1 || failed[0].Path != "b.txt" || failed[0].LastError != "offline" {
		t.Fatalf("failed: %+v %v", failed, err)
	}
	_ = d.EnqueueOperation("s", "b.txt", "upload", 1)
	if failed, _ := d.FailedOperations("s"); len(failed) != 0 {
		t.Fatalf("a new change kept the failure: %+v", failed)
	}
	if ops := claim(t, d, "s"); len(ops) != 1 {
		t.Fatalf("a new change wasn't queued: %+v", ops)
	}
}

// What finishes doesn't remove or retry an operation queued for the same
// path while it ran: that one is newer (pre-v1 #65).
func TestQueueNewerOperationOutlivesTheOneRunning(t *testing.T) {
	d := openTestDB(t)
	_ = d.EnqueueOperation("s", "c.txt", "delete_remote", 0)
	running := claim(t, d, "s")[0]
	_ = d.EnqueueOperation("s", "c.txt", "upload", 1) // restored meanwhile
	if retrying, err := d.FailOperation(running, "offline", 5, 0); err != nil || retrying {
		t.Fatalf("the old delete's failure: retrying %v, %v", retrying, err)
	}
	if err := d.CompleteOperation(running); err != nil {
		t.Fatal(err)
	}
	if got := pending(t, d, "s"); got["c.txt"] != "upload" {
		t.Fatalf("pending %v, want the upload", got)
	}
}
