package server

import (
	"nos/backend/nosd/internal/api"
	"nos/backend/nosd/internal/pools"
	btrfsplan "nos/backend/nosd/internal/storage/btrfs"
)

// The pools, storage, disks and devices areas' bodies (F-15). Scrub and
// balance are in apitypes_maintenance.go.
func init() {
	describe("GET", "/api/v1/disks", opTypes{Out: diskList{}})
	// Also answers {"devices": [], "error": "..."} with 200 when the disks
	// can't be read.
	describe("GET", "/api/v1/devices", opTypes{Out: deviceList{}})

	describe("GET", "/api/v1/pools", opTypes{Out: []pools.Pool{}})
	describe("GET", "/api/v1/pools/candidates", opTypes{Out: []pools.Pool{}})
	describe("GET", "/api/v1/pools/discover", opTypes{Out: []discoveredPool{}})
	describe("GET", "/api/v1/pools/roots", opTypes{Out: poolRootList{}})
	describe("POST", "/api/v1/pools/plan-create", opTypes{In: planCreateRequest{}, Out: createPlanView{}})
	describe("POST", "/api/v1/pools/apply-create", opTypes{In: applyCreateRequest{}, Out: poolTxStarted{}})
	describe("POST", "/api/v1/pools/import", opTypes{In: poolImportRequest{}, Out: poolImportResult{}})

	describe("GET", "/api/v1/pools/tx/{id}/status", opTypes{Out: pools.Tx{}})
	describe("GET", "/api/v1/pools/tx/{id}/log", opTypes{Out: txLogPage{}})
	describe("GET", "/api/v1/pools/tx/{id}/stream", opTypes{Out: notJSON{ContentType: "text/event-stream"}})

	describe("GET", "/api/v1/pools/{id}", opTypes{Out: poolUsageView{}, Free: "usage is nos-agent's btrfs usage report as it wrote it"})
	describe("GET", "/api/v1/pools/{id}/options", opTypes{Out: poolMountOptions{}})
	describe("POST", "/api/v1/pools/{id}/options", opTypes{In: poolMountOptions{}, Out: poolOptionsUpdated{}})
	describe("GET", "/api/v1/pools/{id}/mount-options", opTypes{Out: poolMountOptions{}})
	describe("POST", "/api/v1/pools/{id}/mount-options", opTypes{In: poolMountOptions{}, Out: poolOptionsUpdated{}})
	describe("GET", "/api/v1/pools/{id}/subvolumes", opTypes{Out: []Subvolume{}})
	describe("POST", "/api/v1/pools/{id}/snapshots", opTypes{In: poolSnapshotRequest{}, Out: map[string]any{}, Free: "nos-agent's answer to the snapshot, passed through"})
	describe("POST", "/api/v1/pools/{id}/plan-device", opTypes{In: btrfsplan.DevicePlanRequest{}, Out: devicePlanView{}})
	describe("POST", "/api/v1/pools/{id}/apply-device", opTypes{In: deviceApplyRequest{}, Out: poolTxStarted{}})
	describe("POST", "/api/v1/pools/{id}/plan-destroy", opTypes{In: destroyPlanReq{}, Out: destroyPlanResp{}})
	describe("POST", "/api/v1/pools/{id}/apply-destroy", opTypes{In: destroyApplyRequest{}, Out: destroyApplyResult{}})

	// With ?summary=1 it answers a PoolSummary instead of the list.
	describe("GET", "/api/v1/storage/pools", opTypes{Out: []Pool{}})
	describe("GET", "/api/v1/storage/pools/{uuid}", opTypes{Out: Pool{}})
	describe("GET", "/api/v1/storage/pools/{uuid}/subvols", opTypes{Out: []Subvolume{}})
	describe("GET", "/api/v1/storage/summary", opTypes{Out: api.StorageSummary{}})
}
