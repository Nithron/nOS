package engine

import (
	"testing"
	"time"

	"nos/clients/sync-core/config"
)

// Settings apply without a restart (pre-v1 #80): the poll interval is read
// for each wait, and the bandwidth limit reaches transfers under way.
func TestSettingsApplyLive(t *testing.T) {
	r := newRemoteDeleteEnv(t)
	withServer(t, r, &fakeNos{})
	e := r.e
	e.throttle = newThrottleFor(e.cfg)
	e.settingsChanged = make(chan struct{}, 1)

	if got := e.pollInterval(); got != 30*time.Second {
		t.Fatalf("default poll interval %v", got)
	}
	_ = e.cfg.Update(func(c *config.Config) { c.PollIntervalSecs, c.BandwidthLimitKBps = 300, 64 })
	e.ApplySettings()
	if got := e.pollInterval(); got != 300*time.Second {
		t.Fatalf("poll interval after the change %v", got)
	}
	if l := e.throttle.Limit(); l != 64 {
		t.Fatalf("bandwidth limit after the change %d KB/s", l)
	}
	select {
	case <-e.settingsChanged: // the sync loop restarts its wait
	default:
		t.Fatal("the sync loop wasn't told")
	}
	e.ApplySettings()
	e.ApplySettings() // never blocks when the loop is busy
	_ = e.cfg.Update(func(c *config.Config) { c.PollIntervalSecs, c.BandwidthLimitKBps = 2, 0 })
	e.ApplySettings()
	if got := e.pollInterval(); got != minPollInterval {
		t.Fatalf("poll interval of 2 s became %v, want the minimum", got)
	}
	if l := e.throttle.Limit(); l != 0 {
		t.Fatalf("no limit is %d", l)
	}
}
