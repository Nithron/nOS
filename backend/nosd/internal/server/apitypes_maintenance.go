package server

import "nos/backend/nosd/internal/updates"

// The maintenance areas' bodies (F-15): scrub and balance, SMART, the
// maintenance schedules and the update snapshots under /api/v1/snapshots.
func init() {
	describe("GET", "/api/v1/scrub/status", opTypes{Out: []ScrubStatus{}})
	describe("POST", "/api/v1/scrub/start", opTypes{In: poolTargetRequest{}, Out: poolOpResults{}})
	describe("POST", "/api/v1/scrub/cancel", opTypes{In: poolTargetRequest{}, Out: poolOpResults{}})
	describe("GET", "/api/v1/balance/status", opTypes{Out: []BalanceStatus{}})
	describe("POST", "/api/v1/balance/start", opTypes{In: poolTargetRequest{}, Out: poolOpResults{}})
	describe("POST", "/api/v1/balance/cancel", opTypes{In: poolTargetRequest{}, Out: poolOpResults{}})
	describe("GET", "/api/v1/pools/scrub/status", opTypes{Out: ScrubStatus{}})
	describe("POST", "/api/v1/pools/scrub/start", opTypes{In: poolTargetRequest{}, Out: poolOpResults{}})

	describe("GET", "/api/v1/smart/summary", opTypes{Out: SMARTSummary{}})
	describe("GET", "/api/v1/smart/devices", opTypes{Out: []SMARTDevice{}})
	describe("GET", "/api/v1/smart/device/{device}", opTypes{Out: SMARTDevice{}})
	describe("POST", "/api/v1/smart/scan", opTypes{Out: smartScanResult{}})
	describe("GET", "/api/v1/smart/test/{device}", opTypes{Out: map[string]any{}, Free: "nos-agent's self-test status, passed through"})
	describe("POST", "/api/v1/smart/test/{device}", opTypes{In: smartTestRequest{}, Out: smartTestStarted{}})

	describe("GET", "/api/v1/schedules", opTypes{Out: schedulesView{}})
	describe("POST", "/api/v1/schedules", opTypes{In: Schedules{}, Out: schedulesSaved{}})

	describe("GET", "/api/v1/snapshots/recent", opTypes{Out: []updates.Record{}})
	describe("GET", "/api/v1/snapshots/{tx_id}", opTypes{Out: updates.Record{}})
	describe("POST", "/api/v1/snapshots/prune", opTypes{In: updateSnapshotPruneRequest{}, Out: updateSnapshotPruneResult{}})
}
