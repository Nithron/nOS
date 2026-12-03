package engine

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"nos/clients/sync-core/metered"
)

// runEnv is an engine with its loop and worker running, whose passes only
// count (and wait on gate when it is set).
type runEnv struct {
	e      *Engine
	passes atomic.Int32
	stop   func() // cancels and waits for both goroutines
}

func newRunEnv(t *testing.T, gate chan struct{}) *runEnv {
	t.Helper()
	r := newRemoteDeleteEnv(t)
	withServer(t, r, &fakeNos{})
	old := meteredCheck
	t.Cleanup(func() { meteredCheck = old })
	meteredCheck = func(context.Context) (metered.State, error) { return metered.NotMetered, nil }

	env := &runEnv{e: r.e}
	e := r.e
	ctx, cancel := context.WithCancel(context.Background())
	e.ctx, e.cancel = ctx, cancel
	e.settingsChanged = make(chan struct{}, 1)
	e.syncRequests = make(chan struct{}, 1)
	e.syncPass = func() {
		env.passes.Add(1)
		if gate != nil {
			<-gate
		}
	}
	e.state.Store(int32(StateIdle))
	var wg sync.WaitGroup
	wg.Add(2)
	go func() { defer wg.Done(); e.syncLoop() }()
	go func() { defer wg.Done(); e.syncWorker() }()
	env.stop = func() {
		cancel()
		done := make(chan struct{})
		go func() { wg.Wait(); close(done) }()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Fatal("the sync loop or worker didn't end with the engine")
		}
	}
	return env
}

func waitFor(t *testing.T, what string, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !ok() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// Pause and Resume, however close together and from however many
// goroutines, leave the loop running and the engine able to stop (pre-v1
// #83: they swapped channels under the loop, which could stop polling and
// never end; run with -race).
func TestPauseAndResumeKeepTheLoopRunning(t *testing.T) {
	env := newRunEnv(t, nil)
	e := env.e
	waitFor(t, "the first pass", func() bool { return env.passes.Load() >= 1 })

	var wg sync.WaitGroup
	for g := 0; g < 4; g++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 300; i++ {
				e.Pause()
				e.SyncNow()
				e.Resume()
			}
		}()
	}
	wg.Wait()
	e.Resume()
	if st := e.GetState(); st != StateIdle {
		t.Fatalf("after the last Resume: %v", st)
	}

	// Still syncing when asked, and not while paused.
	before := env.passes.Load()
	e.SyncNow()
	waitFor(t, "a pass after resuming", func() bool { return env.passes.Load() > before })
	e.Pause()
	waitFor(t, "the queue to empty", func() bool { return len(e.syncRequests) == 0 })
	paused := env.passes.Load()
	e.SyncNow()
	time.Sleep(50 * time.Millisecond)
	if env.passes.Load() != paused {
		t.Fatal("a pass ran while paused")
	}
	env.stop()
}

// Sync now pressed many times while a pass runs makes one more pass, not
// one each (pre-v1 #84: a goroutine per share per press queued up).
func TestSyncRequestsDoNotPileUp(t *testing.T) {
	gate := make(chan struct{})
	env := newRunEnv(t, gate)
	waitFor(t, "the first pass", func() bool { return env.passes.Load() == 1 })
	for i := 0; i < 50; i++ {
		env.e.SyncNow()
	}
	gate <- struct{}{} // the first pass ends
	waitFor(t, "the waiting pass", func() bool { return env.passes.Load() == 2 })
	gate <- struct{}{}
	time.Sleep(50 * time.Millisecond)
	if n := env.passes.Load(); n != 2 {
		t.Fatalf("%d passes, want 2", n)
	}
	env.stop()
}

// A pause during a pass stays: the pass's own state changes don't
// overwrite it (it set Syncing, then Idle, and the pause was lost).
func TestAPassDoesNotUndoAPause(t *testing.T) {
	e := &Engine{}
	e.state.Store(int32(StateIdle))
	if !e.transition(StateSyncing, StateIdle, StateSyncing, StateError) {
		t.Fatal("a pass couldn't start")
	}
	e.Pause()
	if e.transition(StateIdle, StateSyncing) || e.GetState() != StatePaused {
		t.Fatalf("after the pass: %v", e.GetState())
	}
	if e.transition(StateSyncing, StateIdle, StateSyncing, StateError) {
		t.Fatal("a new pass started while paused")
	}
	e.Resume()
	if e.GetState() != StateIdle {
		t.Fatalf("after Resume: %v", e.GetState())
	}
}
