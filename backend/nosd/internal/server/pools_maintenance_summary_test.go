package server

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"nos/backend/nosd/internal/api"
	"nos/backend/nosd/internal/pools"
)

// idleAgent answers every pool idle; failScrub makes scrub status fail.
type idleAgent struct{ failScrub bool }

func (a idleAgent) GetJSON(_ context.Context, path string, out any) error {
	if a.failScrub && strings.HasPrefix(path, "/v1/btrfs/scrub/status") {
		return errors.New("agent down")
	}
	if strings.HasPrefix(path, "/v1/btrfs/scrub/status") {
		return json.Unmarshal([]byte(`{"status":"UUID: x\n\tno stats available\n"}`), out)
	}
	return json.Unmarshal([]byte(`{"running":false}`), out)
}

func (idleAgent) PostJSON(context.Context, string, any, any) error { return nil }

// The dashboard's maintenance card is the pools' scrub and balance, from the
// agent (pre-v1 #35: it was always "idle").
func TestMaintenanceSummaryIsThePools(t *testing.T) {
	maintenanceRouter(t, &fakeBtrfsAgent{}) // two mounted pools: a scrubbing, b balancing
	ctx := context.Background()
	for _, c := range []struct {
		name           string
		agent          AgentClient
		scrub, balance string
	}{
		{"running", &fakeBtrfsAgent{}, "running", "running"},
		{"idle", idleAgent{}, "idle", "idle"},
		{"agent fails", idleAgent{failScrub: true}, "unknown", "idle"},
	} {
		got := poolMaintenance{agent: c.agent}.summary(ctx)
		if got.Scrub.State != c.scrub || got.Balance.State != c.balance {
			t.Errorf("%s: scrub %q balance %q, want %q %q", c.name, got.Scrub.State, got.Balance.State, c.scrub, c.balance)
		}
	}

	listPoolsFn = func(context.Context) ([]pools.Pool, error) { return nil, errors.New("findmnt failed") }
	if got := (poolMaintenance{agent: idleAgent{}}).summary(ctx); got != (api.MaintenanceStatus{Scrub: api.MaintenanceOp{State: "unknown"}, Balance: api.MaintenanceOp{State: "unknown"}}) {
		t.Errorf("pools unreadable: %+v, want both unknown", got)
	}
}
