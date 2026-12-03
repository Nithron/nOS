package server

import (
	"context"
	"fmt"
	"net/url"
	"time"

	"nos/backend/nosd/internal/config"
	"nos/backend/nosd/internal/pools"
	"nos/backend/nosd/pkg/agentclient"
	"nos/backend/nosd/pkg/alerts"
)

// The alerts nOS checks for (pre-v1 F-11): every 10 minutes the disks'
// SMART health, each pool's devices, its last scrub and its space; every
// minute the sign-ins. Each check raises an alert for what is wrong and
// resolves the open ones it finds fine again or no longer finds.

type poolHealth struct {
	Missing bool             `json:"missing"`
	Errors  map[string]int64 `json:"errors"`
}

type alertWatch struct {
	engine  *alerts.Engine
	signins *signinWatch
	smart   func(context.Context) []SMARTDevice
	pools   func(context.Context) ([]pools.Pool, error)
	scrub   func(ctx context.Context, mount string) (pools.ScrubInfo, error)
	health  func(ctx context.Context, mount string) (poolHealth, error)
}

func newAlertWatch(engine *alerts.Engine, signins *signinWatch) *alertWatch {
	agent := agentclient.New(config.AgentSocket())
	return &alertWatch{
		engine: engine, signins: signins, smart: collectSMARTDevices, pools: listPoolsFn,
		scrub: func(ctx context.Context, mount string) (pools.ScrubInfo, error) {
			var resp struct {
				Status string `json:"status"`
			}
			err := agent.GetJSON(ctx, "/v1/btrfs/scrub/status?mount="+url.QueryEscape(mount), &resp)
			return pools.ParseScrubStatus(resp.Status), err
		},
		health: func(ctx context.Context, mount string) (poolHealth, error) {
			var h poolHealth
			err := agent.GetJSON(ctx, "/v1/btrfs/health?mount="+url.QueryEscape(mount), &h)
			return h, err
		},
	}
}

const (
	alertCheckEvery  = 10 * time.Minute
	signinSweepEvery = time.Minute
	alertCheckLimit  = 2 * time.Minute
)

func (w *alertWatch) run(ctx context.Context) {
	slow, fast := time.NewTicker(alertCheckEvery), time.NewTicker(signinSweepEvery)
	defer slow.Stop()
	defer fast.Stop()
	first := time.After(time.Minute) // after the start, once things have settled
	for {
		select {
		case <-ctx.Done():
			return
		case <-first:
			w.checkOnce(ctx)
		case <-slow.C:
			w.checkOnce(ctx)
		case <-fast.C:
			if w.signins != nil {
				w.signins.sweep()
			}
		}
	}
}

func (w *alertWatch) checkOnce(parent context.Context) {
	ctx, cancel := context.WithTimeout(parent, alertCheckLimit)
	defer cancel()
	w.checkDisks(ctx)
	w.checkPools(ctx)
}

// resolveGone resolves a kind's open alerts whose key was not seen.
func (w *alertWatch) resolveGone(kind string, seen map[string]bool, detail string) {
	for _, key := range w.engine.OpenKeys(kind) {
		if !seen[key] {
			w.engine.Resolve(kind, key, detail)
		}
	}
}

func (w *alertWatch) checkDisks(ctx context.Context) {
	seen := map[string]bool{}
	for _, d := range w.smart(ctx) {
		passed, knownHealth := d.Attributes["passed"].(bool)
		selfTest, _ := d.Attributes["last_self_test"].(string) // F-2
		if !knownHealth && selfTest == "" {
			seen[d.Device] = true // can't tell: leave it as it is
			continue
		}
		name := d.Device
		if d.Model != "" {
			name += " (" + d.Model + ")"
		}
		switch {
		case knownHealth && !passed:
			seen[d.Device] = true
			w.engine.Raise(alerts.KindDiskSMART, d.Device, alerts.SeverityCritical, "Disk "+d.Device+" is failing",
				"SMART says "+name+" is failing. Copy what is on it elsewhere and replace it.")
		case selfTest == "failed":
			seen[d.Device] = true
			w.engine.Raise(alerts.KindDiskSMART, d.Device, alerts.SeverityCritical, "Disk "+d.Device+" failed its self-test",
				"The last SMART self-test of "+name+" failed. Copy what is on it elsewhere and replace it.")
		}
	}
	w.resolveGone(alerts.KindDiskSMART, seen, "SMART no longer says this disk is failing.")
}

func poolName(p pools.Pool) string {
	if p.Label != "" {
		return p.Label
	}
	return p.ID
}

func (w *alertWatch) checkPools(ctx context.Context) {
	list, err := w.pools(ctx)
	if err != nil {
		return // can't tell: leave the alerts as they are
	}
	set := w.engine.GetSettings()
	degraded, scrubbed, full := map[string]bool{}, map[string]bool{}, map[string]bool{}
	for _, p := range list {
		name := poolName(p)
		if p.Mount != "" {
			if h, err := w.health(ctx, p.Mount); err != nil {
				degraded[p.ID] = true // can't tell
			} else if h.Missing {
				degraded[p.ID] = true
				w.engine.Raise(alerts.KindPoolDegraded, p.ID, alerts.SeverityCritical, "Pool "+name+" is missing a device",
					"A device of pool "+name+" is missing. Its data has no redundancy left until it is replaced.")
			} else if len(h.Errors) > 0 {
				degraded[p.ID] = true
				var n int64
				for _, c := range h.Errors {
					n += c
				}
				w.engine.Raise(alerts.KindPoolDegraded, p.ID, alerts.SeverityWarning, "Pool "+name+" has device errors",
					fmt.Sprintf("Btrfs counted %d read, write or checksum errors on %d device(s) of pool %s.", n, len(h.Errors), name))
			}
			if s, err := w.scrub(ctx, p.Mount); err != nil || s.Status == "running" {
				scrubbed[p.ID] = true // can't tell yet
			} else if s.Status == "finished" && s.Errors > 0 {
				scrubbed[p.ID] = true
				w.engine.Raise(alerts.KindPoolScrub, p.ID, alerts.SeverityCritical, "The scrub of pool "+name+" found errors",
					fmt.Sprintf("The last scrub of pool %s found %d error(s).", name, s.Errors))
			}
		}
		if p.Size > 0 {
			used := float64(p.Used) * 100 / float64(p.Size)
			sev := alerts.Severity("")
			switch {
			case used >= set.SpaceCritical:
				sev = alerts.SeverityCritical
			case used >= set.SpaceWarning:
				sev = alerts.SeverityWarning
			case used >= set.SpaceWarning-5:
				// Between: an open alert stays, none opens.
				for _, k := range w.engine.OpenKeys(alerts.KindPoolSpace) {
					if k == p.ID {
						full[p.ID] = true
					}
				}
			}
			if sev != "" {
				full[p.ID] = true
				w.engine.Raise(alerts.KindPoolSpace, p.ID, sev, fmt.Sprintf("Pool %s is %.0f %% full", name, used),
					fmt.Sprintf("%.0f %% of pool %s is used.", used, name))
			}
		}
	}
	w.resolveGone(alerts.KindPoolDegraded, degraded, "All of the pool's devices are there, without errors.")
	w.resolveGone(alerts.KindPoolScrub, scrubbed, "The pool's last scrub found no errors.")
	w.resolveGone(alerts.KindPoolSpace, full, "The pool has room again.")
}
