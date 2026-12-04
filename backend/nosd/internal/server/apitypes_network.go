package server

import "net/http"

// The network interfaces' bodies and the confirm-or-revert of an address
// change (F-15).
func init() {
	describe("GET", "/api/v1/network/interfaces", opTypes{Out: networkInterfaceList{}})
	describe("GET", "/api/v1/network/interfaces/{iface}", opTypes{Out: NetworkInterface{}})
	// Also 200 with networkApplied ({"status":"ok"}) when the change needs
	// no confirming: the agent's stack has no confirm step, or the agent is
	// bypassed in tests.
	describe("POST", "/api/v1/network/interfaces/{iface}", opTypes{In: NetworkConfig{}, Out: networkChangePending{}, Status: http.StatusAccepted})
	describe("GET", "/api/v1/network/pending", opTypes{Out: networkPendingState{}})
	describe("POST", "/api/v1/network/keep", opTypes{Out: networkChangeResult{}})
	describe("POST", "/api/v1/network/revert", opTypes{Out: networkChangeResult{}})
	describe("POST", "/api/v1/network-confirm", opTypes{In: networkConfirmRequest{}, Out: networkChangeResult{}})

	describe("GET", "/api/v1/remote/status", opTypes{Out: remoteStatus{}})
}
