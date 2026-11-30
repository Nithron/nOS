package engine

import (
	"time"

	"nos/clients/sync-core/api"
	"nos/clients/sync-core/config"
)

const (
	// defaultPollInterval is the wait between syncs when none is set.
	defaultPollInterval = 30 * time.Second
	// minPollInterval is the shortest wait between syncs.
	minPollInterval = 5 * time.Second
)

// newThrottleFor makes the bandwidth limit of cfg.
func newThrottleFor(cfg *config.Config) *api.Throttle {
	return api.NewThrottle(cfg.GetBandwidthLimitKBps())
}

// pollInterval is the wait between syncs, read from the settings each time
// (pre-v1 #80: it was read once, at start).
func (e *Engine) pollInterval() time.Duration {
	secs := e.cfg.GetPollIntervalSecs()
	switch {
	case secs <= 0:
		return defaultPollInterval
	case time.Duration(secs)*time.Second < minPollInterval:
		return minPollInterval
	}
	return time.Duration(secs) * time.Second
}

// ApplySettings makes changed settings take effect now (pre-v1 #80): the
// bandwidth limit, for transfers under way too, and the poll interval,
// whose wait starts again. Call it after the configuration changed.
func (e *Engine) ApplySettings() {
	e.throttle.SetLimit(e.cfg.GetBandwidthLimitKBps())
	select {
	case e.settingsChanged <- struct{}{}:
	default: // the loop already has one to read
	}
}
