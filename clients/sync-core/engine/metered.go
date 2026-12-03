package engine

import (
	"context"
	"time"

	"nos/clients/sync-core/metered"
)

// meteredCheck asks the system whether the connection is metered; tests
// replace it.
var meteredCheck = metered.Check

// meteredCheckTimeout bounds one question to the system.
const meteredCheckTimeout = 3 * time.Second

// holdForMetered reports whether the loop's own syncs wait: the connection
// is metered and the settings don't allow syncing on one (pre-v1 #80, the
// setting did nothing). A system that doesn't say, or a check that fails,
// doesn't hold the sync. A sync the user asks for (Sync now, Retry) isn't
// held.
func (e *Engine) holdForMetered() bool {
	hold := false
	if !e.cfg.GetSyncOnMetered() {
		ctx, cancel := context.WithTimeout(e.ctx, meteredCheckTimeout)
		st, err := meteredCheck(ctx)
		cancel()
		if err != nil {
			e.logger.Debug().Err(err).Msg("Can't tell whether the connection is metered; syncing")
		}
		hold = err == nil && st == metered.Metered
	}
	if was := e.meteredHold.Swap(hold); was != hold {
		if hold {
			e.logger.Info().Msg("The connection is metered: syncing waits for another one (Sync on metered connections is off)")
		} else {
			e.logger.Info().Msg("Syncing again: the connection isn't metered, or metered connections are allowed")
		}
	}
	return hold
}

// WaitingForUnmetered reports whether the loop's syncs are waiting for a
// connection that isn't metered.
func (e *Engine) WaitingForUnmetered() bool { return e.meteredHold.Load() }

// autoSync is a sync the loop starts on its own: not while paused, not
// while a metered connection holds it.
func (e *Engine) autoSync() {
	if e.getState() == StatePaused || e.holdForMetered() {
		return
	}
	e.SyncNow()
}
