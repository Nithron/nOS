package config

import "os"

// AgentSocket is nos-agent's unix socket. NOS_AGENT_SOCKET overrides it
// (development and tests run a stand-in agent elsewhere).
func (c Config) AgentSocket() string { return AgentSocket() }

// AgentSocket is the socket for code without a Config at hand. It is the
// one place that names the path (pre-v1 #43: seven handlers hard-coded it
// and ignored NOS_AGENT_SOCKET).
func AgentSocket() string {
	if p := os.Getenv("NOS_AGENT_SOCKET"); p != "" {
		return p
	}
	return "/run/nos-agent.sock"
}
