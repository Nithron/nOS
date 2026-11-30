package engine

import (
	"errors"
	"time"
)

// ErrNotConfigured: the client isn't paired; starting again won't help.
var ErrNotConfigured = errors.New("sync client not configured")

// startRetryDelays are the waits between start attempts; the last repeats.
var startRetryDelays = []time.Duration{5 * time.Second, 10 * time.Second, 30 * time.Second, time.Minute, 2 * time.Minute, 5 * time.Minute}

// StartRetrying starts the engine and, while it can't (the server out of
// reach: offline at login, the NAS asleep), tries again after growing
// waits until it starts or the engine is stopped (pre-v1 #74: one failed
// start was final; the daemon exited and the desktop app never synced until
// it was restarted). An unpaired client isn't retried.
func (e *Engine) StartRetrying() error {
	for attempt := 0; ; attempt++ {
		err := e.Start()
		if err == nil || errors.Is(err, ErrNotConfigured) {
			return err
		}
		wait := startRetryDelays[min(attempt, len(startRetryDelays)-1)]
		e.logger.Warn().Err(err).Dur("retry_in", wait).Msg("Sync not started; trying again")
		select {
		case <-e.ctx.Done():
			return err
		case <-time.After(wait):
		}
	}
}
