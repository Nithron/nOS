package server

import (
	"context"
	"errors"
	"sort"
	"testing"

	"github.com/rs/zerolog"
	"nos/backend/nosd/internal/pools"
	"nos/backend/nosd/pkg/alerts"
)

func openAlerts(e *alerts.Engine) []string {
	var out []string
	for _, a := range e.ActiveAlerts() {
		out = append(out, a.Kind+" "+a.Key+" "+string(a.Severity))
	}
	sort.Strings(out)
	return out
}

func TestAlertWatch(t *testing.T) {
	engine := alerts.NewEngine(zerolog.Nop(), t.TempDir(), nil, nil)
	disks := []SMARTDevice{
		{Device: "/dev/sda", Model: "WD Red", Attributes: map[string]any{"passed": false}},
		{Device: "/dev/sdb", Attributes: map[string]any{"passed": true}},
		{Device: "/dev/sdc"}, // can't tell
		{Device: "/dev/sde", Attributes: map[string]any{"passed": true, "last_self_test": "failed"}},
	}
	list := []pools.Pool{
		{ID: "u1", Label: "tank", Mount: "/srv/tank", Size: 100, Used: 87},
		{ID: "u2", Label: "media", Mount: "/srv/media", Size: 100, Used: 10},
	}
	var listErr error
	health := map[string]poolHealth{"/srv/tank": {Missing: true}, "/srv/media": {Errors: map[string]int64{"/dev/sdd": 3}}}
	scrubs := map[string]pools.ScrubInfo{"/srv/tank": {Status: "finished"}, "/srv/media": {Status: "finished", Errors: 2}}
	w := &alertWatch{
		engine: engine,
		smart:  func(context.Context) []SMARTDevice { return disks },
		pools:  func(context.Context) ([]pools.Pool, error) { return list, listErr },
		scrub:  func(_ context.Context, m string) (pools.ScrubInfo, error) { return scrubs[m], nil },
		health: func(_ context.Context, m string) (poolHealth, error) { return health[m], nil },
	}
	w.checkOnce(context.Background())
	want := []string{
		"disk.smart /dev/sda critical", "disk.smart /dev/sde critical", "pool.degraded u1 critical", "pool.degraded u2 warning",
		"pool.scrub u2 critical", "pool.space u1 warning",
	}
	if got := openAlerts(engine); len(got) != len(want) || got[1] != want[1] || got[5] != want[5] {
		t.Fatalf("first check:\n%v\nwant\n%v", got, want)
	}

	// The pools can't be listed: nothing changes.
	listErr = errors.New("btrfs: timeout")
	w.checkOnce(context.Background())
	if got := openAlerts(engine); len(got) != 6 {
		t.Fatalf("after a failed listing: %v", got)
	}
	listErr = nil

	// All fixed; tank down to 82 %, inside the margin: its space alert stays.
	disks[0].Attributes["passed"] = true
	disks[3].Attributes["last_self_test"] = "passed"
	health = map[string]poolHealth{}
	scrubs = map[string]pools.ScrubInfo{"/srv/media": {Status: "finished"}}
	list[0].Used = 82
	w.checkOnce(context.Background())
	if got := openAlerts(engine); len(got) != 1 || got[0] != "pool.space u1 warning" {
		t.Fatalf("after the fixes: %v", got)
	}
	list[0].Used = 96
	w.checkOnce(context.Background())
	if got := openAlerts(engine); len(got) != 1 || got[0] != "pool.space u1 critical" {
		t.Fatalf("fuller: %v", got)
	}
	list[0].Used = 79
	w.checkOnce(context.Background())
	if got := openAlerts(engine); len(got) != 0 {
		t.Fatalf("room again: %v", got)
	}
	// Below the warning but inside the margin, no alert opens.
	list[0].Used = 83
	w.checkOnce(context.Background())
	if got := openAlerts(engine); len(got) != 0 {
		t.Fatalf("opened inside the margin: %v", got)
	}
}
