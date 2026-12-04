package server

import (
	"nos/backend/nosd/pkg/net"
)

// The firewall, WireGuard, HTTPS and remote access wizard's bodies (F-15).
func init() {
	describe("GET", "/api/v1/net/status", opTypes{Out: net.NetworkStatus{}})

	describe("GET", "/api/v1/net/firewall/state", opTypes{Out: net.FirewallState{}})
	describe("POST", "/api/v1/net/firewall/plan", opTypes{In: net.PlanFirewallRequest{}, Out: net.FirewallPlan{}})
	describe("POST", "/api/v1/net/firewall/apply", opTypes{In: net.ApplyFirewallRequest{}, Out: netActionResult{}})
	describe("POST", "/api/v1/net/firewall/confirm", opTypes{Out: netActionResult{}})
	describe("POST", "/api/v1/net/firewall/rollback", opTypes{Out: netActionResult{}})

	describe("GET", "/api/v1/net/wg/state", opTypes{Out: net.WireGuardConfig{}})
	describe("POST", "/api/v1/net/wg/enable", opTypes{In: net.EnableWireGuardRequest{}, Out: netActionResult{}})
	describe("POST", "/api/v1/net/wg/disable", opTypes{Out: netActionResult{}})
	describe("POST", "/api/v1/net/wg/peers/add", opTypes{In: net.AddWireGuardPeerRequest{}, Out: net.WireGuardPeerConfig{}})
	// The peer is named by the query parameter id, not a body.
	describe("POST", "/api/v1/net/wg/peers/remove", opTypes{Out: netActionResult{}})

	describe("GET", "/api/v1/net/https/config", opTypes{Out: net.HTTPSConfig{}})
	describe("POST", "/api/v1/net/https/configure", opTypes{In: net.ConfigureHTTPSRequest{}, Out: netActionResult{}})
	describe("POST", "/api/v1/net/https/test", opTypes{Out: netActionResult{}})

	describe("POST", "/api/v1/net/wizard/start", opTypes{Out: net.RemoteAccessWizardState{}})
	describe("GET", "/api/v1/net/wizard/state", opTypes{Out: net.RemoteAccessWizardState{}})
	describe("POST", "/api/v1/net/wizard/next", opTypes{
		In:   map[string]any{},
		Out:  net.RemoteAccessWizardState{},
		Free: "The request is the current step's fields, which depend on the step (access_mode; server_cidr, listen_port, endpoint_hostname, dns; mode, domain, email, dns_provider, dns_api_key); fields of the wrong type are ignored.",
	})
	describe("POST", "/api/v1/net/wizard/complete", opTypes{Out: netActionResult{}})
}
