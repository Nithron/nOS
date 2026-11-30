package engine

import (
	"context"
	"errors"
	"testing"

	"nos/clients/sync-core/config"
	"nos/clients/sync-core/metered"
)

// On a metered connection the loop's own syncs wait, unless the settings
// allow metered connections (pre-v1 #80: the setting did nothing). A
// system that doesn't say, or a check that fails, doesn't hold the sync.
func TestMeteredHold(t *testing.T) {
	r := newRemoteDeleteEnv(t)
	withServer(t, r, &fakeNos{})
	e := r.e
	old := meteredCheck
	t.Cleanup(func() { meteredCheck = old })
	answer := func(st metered.State, err error) {
		meteredCheck = func(context.Context) (metered.State, error) { return st, err }
	}

	cases := []struct {
		allow bool
		st    metered.State
		err   error
		hold  bool
	}{
		{false, metered.Metered, nil, true},
		{true, metered.Metered, nil, false},
		{false, metered.NotMetered, nil, false},
		{false, metered.Unknown, nil, false},
		{false, metered.Metered, errors.New("no answer"), false},
	}
	for _, c := range cases {
		_ = e.cfg.Update(func(cf *config.Config) { cf.SyncOnMetered = c.allow })
		answer(c.st, c.err)
		if got := e.holdForMetered(); got != c.hold {
			t.Errorf("allow %v, %v, err %v: hold %v, want %v", c.allow, c.st, c.err, got, c.hold)
		}
		if e.WaitingForUnmetered() != c.hold {
			t.Errorf("allow %v, %v: WaitingForUnmetered %v", c.allow, c.st, e.WaitingForUnmetered())
		}
	}
}
