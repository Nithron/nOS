package api

import (
	"context"
	"errors"
	"testing"

	"nos/backend/nosd/internal/pools"
)

// The dashboard's storage is the pools: each counted once, no made-up pool
// (pre-v1 #31: online and total were always 1, and every mount, subvolumes
// included, was added up).
func TestStorageSummaryIsThePools(t *testing.T) {
	old := listPools
	t.Cleanup(func() { listPools = old })

	listPools = func(context.Context) ([]pools.Pool, error) {
		return []pools.Pool{
			{ID: "a", Mount: "/srv/pool/a", Size: 1000, Used: 300},
			{ID: "b", Mount: "/srv/pool/b", Size: 4000, Used: 1000},
		}, nil
	}
	if got := getStorageSummary(context.Background()); got != (StorageSummary{TotalBytes: 5000, UsedBytes: 1300, PoolsOnline: 2, PoolsTotal: 2}) {
		t.Errorf("two pools: %+v", got)
	}
	listPools = func(context.Context) ([]pools.Pool, error) { return []pools.Pool{}, nil }
	if got := getStorageSummary(context.Background()); got != (StorageSummary{}) {
		t.Errorf("no pools: %+v", got)
	}
	listPools = func(context.Context) ([]pools.Pool, error) { return nil, errors.New("findmnt: timeout") }
	if got := getStorageSummary(context.Background()); got != (StorageSummary{}) {
		t.Errorf("a listing error: %+v", got)
	}
}
