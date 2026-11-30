package server

import (
	"errors"
	"strings"
	"testing"
)

// A service's state and whether it starts at boot come from systemd, not
// from a list (pre-v1 #35: every status was "unknown", and "enabled" was
// true for two services and assumed for the rest).
func TestServiceStateFromSystemd(t *testing.T) {
	old := systemctlQuery
	t.Cleanup(func() { systemctlQuery = old })
	answers := map[string]string{
		"is-active caddy": "active", "is-enabled caddy": "enabled",
		"is-active smbd": "inactive", "is-enabled smbd": "disabled",
		"is-active docker": "failed", "is-enabled docker": "enabled",
		"is-active nfs-server": "activating", "is-enabled nfs-server": "masked",
	}
	systemctlQuery = func(args ...string) (string, error) {
		out, ok := answers[strings.Join(args, " ")]
		if !ok {
			return "", errors.New("unknown unit")
		}
		if out != "active" && out != "enabled" {
			return out, errors.New("exit status 3") // systemctl exits non-zero, with the word
		}
		return out, nil
	}
	h := &SystemHandler{}
	for _, c := range []struct {
		unit, status string
		enabled      bool
	}{
		{"caddy", "running", true},
		{"smbd", "stopped", false},
		{"docker", "failed", true},
		{"nfs-server", "unknown", false},
		{"nos-agent", "unknown", false},
	} {
		if got := h.checkServiceStatus(c.unit); got != c.status {
			t.Errorf("%s status %q, want %q", c.unit, got, c.status)
		}
		if got := h.isServiceEnabled(c.unit); got != c.enabled {
			t.Errorf("%s enabled %v, want %v", c.unit, got, c.enabled)
		}
	}
}
