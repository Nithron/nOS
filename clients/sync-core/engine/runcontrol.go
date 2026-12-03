package engine

import (
	"slices"
	"time"

	"nos/clients/sync-core/api"
)

// Pausing, resuming and asking for a sync (pre-v1 #83, #84). Pause and
// Resume used to close and replace two channels that the sync loop read
// without a lock: a pause and a resume close together left the loop waiting
// on a channel nobody would close, so polling stopped, and that wait didn't
// watch the engine's context, so the loop never ended. Each Sync now started
// a goroutine per share, and they queued up behind the sync lock. Now a
// pause is the state alone, changed only from the states it may replace,
// and one worker runs the passes: one at a time, with at most one waiting.

// Pause stops syncing until Resume. A pass under way finishes.
func (e *Engine) Pause() {
	if e.transition(StatePaused, StateIdle, StateSyncing, StateError, StateStarting) {
		e.logger.Info().Msg("Sync paused")
	}
}

// Resume syncs again after Pause, and looks for what changed meanwhile.
func (e *Engine) Resume() {
	if !e.transition(StateIdle, StatePaused) {
		return
	}
	e.logger.Info().Msg("Sync resumed")
	// Changes made while paused were not queued (pre-v1 #67).
	e.watchersMu.Lock()
	for shareID, w := range e.watchers {
		go e.scanShare(shareID, w.Root(), w.Excluded)
	}
	e.watchersMu.Unlock()
}

// SyncNow asks for a sync of every share. While one runs, the requests
// that come in make one more pass after it, not one each.
func (e *Engine) SyncNow() {
	if e.getState() == StatePaused {
		return
	}
	select {
	case e.syncRequests <- struct{}{}:
	default: // a pass is already waiting
	}
}

// syncWorker runs the passes SyncNow asks for, one at a time, until the
// engine stops.
func (e *Engine) syncWorker() {
	for {
		select {
		case <-e.ctx.Done():
			return
		case <-e.syncRequests:
			e.syncPass()
		}
	}
}

// syncAll syncs each enabled share in turn, with the share list read
// again when it is due.
func (e *Engine) syncAll() {
	e.refreshSharesIfDue()
	e.pruneActivityIfDue()
	e.sharesMu.RLock()
	shares := append([]api.SyncShare(nil), e.shares...)
	e.sharesMu.RUnlock()
	for _, share := range shares {
		if e.ctx.Err() != nil {
			return
		}
		if e.isShareEnabled(share.ID) {
			e.syncShare(share.ID, share.Name)
		}
	}
}

// transition sets the state to to if it is one of from, and reports
// whether it did. A pause or a stop is never overwritten by a state from a
// pass that was already running.
func (e *Engine) transition(to State, from ...State) bool {
	for {
		cur := State(e.state.Load())
		if !slices.Contains(from, cur) {
			return false
		}
		if e.state.CompareAndSwap(int32(cur), int32(to)) {
			if cur != to && e.onStateChange != nil {
				e.onStateChange(to)
			}
			return true
		}
	}
}

// The activity log keeps 30 days, at most 20,000 entries, pruned once a
// day (pre-v1 #87: it was never pruned).
const (
	activityKeepAge   = 30 * 24 * time.Hour
	activityKeepCount = 20000
	activityPruneGap  = 24 * time.Hour
)

// pruneActivityIfDue prunes the activity log when a day has passed since
// the last time (or it never ran in this process).
func (e *Engine) pruneActivityIfDue() {
	if time.Since(time.Unix(0, e.activityPruned.Load())) < activityPruneGap {
		return
	}
	e.activityPruned.Store(time.Now().UnixNano())
	e.dbErr("PruneActivityLog", e.database.PruneActivityLog(activityKeepAge, activityKeepCount))
}
