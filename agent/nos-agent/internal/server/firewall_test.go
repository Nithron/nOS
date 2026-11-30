package server

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFirewallApply_RejectsTooLarge(t *testing.T) {
	payload := map[string]any{
		"ruleset_text": strings.Repeat("a", 200*1024+1),
		"persist":      false,
	}
	b, _ := json.Marshal(payload)
	req := httptest.NewRequest(http.MethodPost, "/v1/firewall/apply", bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()

	handleFirewallApply(rr, req)

	if rr.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("expected 413, got %d", rr.Code)
	}
}

func TestFirewallApply_RejectsForbiddenChars(t *testing.T) {
	for _, bad := range []string{"table inet filter { `backtick` }", "table inet filter { $(whoami) }"} {
		payload := map[string]any{
			"ruleset_text": bad,
			"persist":      false,
		}
		b, _ := json.Marshal(payload)
		req := httptest.NewRequest(http.MethodPost, "/v1/firewall/apply", bytes.NewReader(b))
		req.Header.Set("Content-Type", "application/json")
		rr := httptest.NewRecorder()

		handleFirewallApply(rr, req)

		if rr.Code != http.StatusBadRequest {
			t.Fatalf("expected 400 for input %q, got %d", bad, rr.Code)
		}
	}
}

// What nosd's firewall renders (pkg/net/nftrules.go RenderScript).
const nosRenderedScript = `table inet nos
delete table inet nos
table inet nos {
	chain input {
		type filter hook input priority 0; policy drop;
		ct state invalid drop
		iifname "lo" accept comment "Loopback"
		ct state established,related accept comment "Replies to connections this system opened"
		ip saddr { 10.0.0.0/8, 192.168.0.0/16 } tcp dport { 139, 445 } accept comment "SMB file sharing: include the LAN"
	}
}
`

func withFirewallHost(t *testing.T) (dir string, ran *[]string) {
	t.Helper()
	dir = t.TempDir()
	oldCmd, oldPersist, oldDir := firewallCommand, firewallPersistPath, firewallDir
	firewallPersistPath, firewallDir = filepath.Join(dir, "nftables.d", "nos.nft"), filepath.Join(dir, "fw")
	var calls []string
	firewallCommand = func(_ context.Context, args ...string) (string, error) {
		calls = append(calls, "nft "+strings.Join(args, " "))
		return "", nil
	}
	t.Cleanup(func() { firewallCommand, firewallPersistPath, firewallDir = oldCmd, oldPersist, oldDir })
	return dir, &calls
}

func applyFirewall(t *testing.T, script string, persist bool) *httptest.ResponseRecorder {
	t.Helper()
	b, _ := json.Marshal(map[string]any{"ruleset_text": script, "persist": persist})
	rr := httptest.NewRecorder()
	handleFirewallApply(rr, httptest.NewRequest(http.MethodPost, "/v1/firewall/apply", bytes.NewReader(b)))
	return rr
}

// nOS's own table is replaced and saved for boot; nothing else is run (it
// enabled nftables.service, whose config flushes every table).
func TestFirewallApplyReplacesOnlyNosTable(t *testing.T) {
	_, ran := withFirewallHost(t)
	if rr := applyFirewall(t, nosRenderedScript, true); rr.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rr.Code, rr.Body)
	}
	pending := filepath.Join(firewallDir, "pending.nft")
	want := []string{"nft -c -f " + pending, "nft -f " + pending}
	if strings.Join(*ran, "|") != strings.Join(want, "|") {
		t.Fatalf("ran %v, want %v", *ran, want)
	}
	saved, err := os.ReadFile(firewallPersistPath)
	if err != nil || string(saved) != nosRenderedScript {
		t.Fatalf("saved for boot: %q %v", saved, err)
	}
}

// Scripts that reach outside table inet nos are refused before nft runs.
func TestFirewallApplyRefusesOtherTables(t *testing.T) {
	_, ran := withFirewallHost(t)
	for _, bad := range []string{
		"include \"/etc/shadow\"\n",
		"table inet nos {\n}\ninclude \"/root/.ssh/id_ed25519\"\n",
		"flush ruleset\n",
		"table ip nat {\n}\n",
		"delete table ip filter\n",
		"add rule ip filter INPUT accept\n",
		"flush chain inet docker forward\n",
	} {
		if rr := applyFirewall(t, bad, false); rr.Code != http.StatusBadRequest {
			t.Errorf("%q: status %d", bad, rr.Code)
		}
	}
	if len(*ran) != 0 {
		t.Fatalf("nft ran for a refused script: %v", *ran)
	}
}
