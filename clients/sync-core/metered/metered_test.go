package metered

import (
	"context"
	"testing"
	"time"
)

// NetworkManager's Metered property (NMMetered): yes and guess-yes are
// metered, no and guess-no aren't, unknown is unknown.
func TestFromNetworkManager(t *testing.T) {
	for v, want := range map[uint32]State{0: Unknown, 1: Metered, 2: NotMetered, 3: Metered, 4: NotMetered, 9: Unknown} {
		if got := fromNetworkManager(v); got != want {
			t.Errorf("NMMetered %d: %v, want %v", v, got, want)
		}
	}
}

// Windows' connectivity hint: a fixed or variable cost, over the data limit
// or roaming is metered; unrestricted isn't; unknown is unknown.
func TestFromConnectivityHint(t *testing.T) {
	cases := []struct {
		cost          int32
		over, roaming bool
		want          State
	}{
		{0, false, false, Unknown},
		{1, false, false, NotMetered},
		{2, false, false, Metered},
		{3, false, false, Metered},
		{1, true, false, Metered},
		{1, false, true, Metered},
	}
	for _, c := range cases {
		if got := fromConnectivityHint(c.cost, c.over, c.roaming); got != c.want {
			t.Errorf("cost %d over %v roaming %v: %v, want %v", c.cost, c.over, c.roaming, got, c.want)
		}
	}
}

// The check on this system answers without an error, quickly (on a system
// that doesn't say: Unknown). CI runs it on Linux, Windows and macOS.
func TestCheckOnThisSystem(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	start := time.Now()
	st, err := Check(ctx)
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	if time.Since(start) > 3*time.Second {
		t.Fatalf("Check took %v", time.Since(start))
	}
	t.Logf("this system's connection: %v", st)
}
