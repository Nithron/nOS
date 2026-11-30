package server

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// nos-agent's socket comes from the configuration (cfg.AgentSocket, which
// NOS_AGENT_SOCKET overrides), never a path written into a handler (pre-v1
// #43: seven places hard-coded it, so they ignored the setting).
func TestAgentSocketIsNotHardCoded(t *testing.T) {
	_ = filepath.WalkDir("../..", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		if filepath.Base(filepath.Dir(path)) == "config" {
			return nil // the one place that names it
		}
		b, _ := os.ReadFile(path)
		if strings.Contains(string(b), `"/run/nos-agent.sock"`) {
			t.Errorf("%s names the agent socket; use the configuration", path)
		}
		return nil
	})
}

// The device goes into the agent's query escaped (pre-v1 #43: two SMART
// calls pasted it in as it came).
func TestSmartQueryEscapesTheDevice(t *testing.T) {
	if got, want := smartQuery("/dev/sda&test=long"), "/v1/smart?device=%2Fdev%2Fsda%26test%3Dlong"; got != want {
		t.Fatalf("smartQuery = %q, want %q", got, want)
	}
}
