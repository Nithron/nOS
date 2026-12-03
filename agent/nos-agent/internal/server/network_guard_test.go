package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

// resetNetGuard forgets a waiting change (tests only).
func resetNetGuard() {
	netGuard.mu.Lock()
	defer netGuard.mu.Unlock()
	if netGuard.timer != nil {
		netGuard.timer.Stop()
	}
	netGuard.pending, netGuard.timer = nil, nil
}

func configure(t *testing.T, params map[string]interface{}) *httptest.ResponseRecorder {
	t.Helper()
	res := httptest.NewRecorder()
	handleConfigureNetwork(res, params)
	return res
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		return "<missing>"
	}
	return string(b)
}

var static10 = map[string]interface{}{
	"interface": "eth0", "dhcp": false,
	"ipv4_address": "192.0.2.10/24", "ipv4_gateway": "192.0.2.1",
	"dns": []interface{}{"192.0.2.53"},
}

const dhcpFile = "[Match]\nName=eth0\n\n[Network]\nDHCP=yes\n"

// A kept change stays, and only the one interface is reconfigured.
func TestNetworkChangeIsKeptWhenConfirmed(t *testing.T) {
	f := useFakeSystem(t, false)
	path := networkdFile("eth0")
	if err := writeRootFile(path, dhcpFile); err != nil {
		t.Fatal(err)
	}
	res := configure(t, static10)
	if res.Code != http.StatusOK {
		t.Fatalf("configure: %d %s", res.Code, res.Body.String())
	}
	var ans map[string]string
	_ = json.Unmarshal(res.Body.Bytes(), &ans)
	if ans["status"] != "pending" || ans["revert_at"] == "" {
		t.Fatalf("answer: %s", res.Body.String())
	}
	want := "[Match]\nName=eth0\n\n[Network]\nAddress=192.0.2.10/24\nGateway=192.0.2.1\nDNS=192.0.2.53\n"
	if got := readFile(t, path); got != want {
		t.Fatalf("file:\n%s", got)
	}
	joined := strings.Join(f.ran, "\n")
	if !strings.Contains(joined, "networkctl reload\nnetworkctl reconfigure eth0") || strings.Contains(joined, "restart systemd-networkd") {
		t.Fatalf("commands:\n%s", joined)
	}
	if err := netGuard.confirm("eth0"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(networkPendingFile); !os.IsNotExist(err) {
		t.Fatalf("pending file left: %v", err)
	}
	if err := netGuard.confirm("eth0"); err != errNoNetworkPending {
		t.Fatalf("second confirm: %v", err)
	}
	if got := readFile(t, path); got != want {
		t.Fatalf("file after confirm:\n%s", got)
	}
}

// Not confirmed in time: the previous file is back and applied.
func TestNetworkChangeIsRevertedWhenNotConfirmed(t *testing.T) {
	f := useFakeSystem(t, false)
	old := networkRevertAfter
	networkRevertAfter = 50 * time.Millisecond
	t.Cleanup(func() { networkRevertAfter = old })
	path := networkdFile("eth0")
	if err := writeRootFile(path, dhcpFile); err != nil {
		t.Fatal(err)
	}
	if res := configure(t, static10); res.Code != http.StatusOK {
		t.Fatalf("configure: %d %s", res.Code, res.Body.String())
	}
	deadline := time.Now().Add(5 * time.Second)
	for readFile(t, path) != dhcpFile {
		if time.Now().After(deadline) {
			t.Fatalf("not reverted:\n%s", readFile(t, path))
		}
		time.Sleep(10 * time.Millisecond)
	}
	for {
		netGuard.mu.Lock()
		done := netGuard.pending == nil
		netGuard.mu.Unlock()
		if done {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if n := strings.Count(strings.Join(f.ran, "\n"), "networkctl reconfigure eth0"); n != 2 {
		t.Fatalf("reconfigured %d times, want 2 (apply, revert):\n%s", n, strings.Join(f.ran, "\n"))
	}
	if _, err := os.Stat(networkPendingFile); !os.IsNotExist(err) {
		t.Fatalf("pending file left: %v", err)
	}
}

// No file before: reverting removes the new one.
func TestNetworkRevertRemovesANewFile(t *testing.T) {
	useFakeSystem(t, false)
	if res := configure(t, static10); res.Code != http.StatusOK {
		t.Fatalf("configure: %d %s", res.Code, res.Body.String())
	}
	if err := netGuard.revertNow("eth0"); err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, networkdFile("eth0")); got != "<missing>" {
		t.Fatalf("file left:\n%s", got)
	}
}

// One change at a time; a failed apply puts the previous file back at once.
func TestNetworkChangeBusyAndFailedApply(t *testing.T) {
	f := useFakeSystem(t, false)
	if res := configure(t, static10); res.Code != http.StatusOK {
		t.Fatalf("configure: %d %s", res.Code, res.Body.String())
	}
	if res := configure(t, map[string]interface{}{"interface": "eth0", "dhcp": true}); res.Code != http.StatusConflict {
		t.Fatalf("second change: %d %s", res.Code, res.Body.String())
	}
	resetNetGuard()
	_ = os.Remove(networkPendingFile)
	path := networkdFile("eth0")
	if err := writeRootFile(path, dhcpFile); err != nil {
		t.Fatal(err)
	}
	f.fail["networkctl reload"] = true
	if res := configure(t, static10); res.Code != http.StatusInternalServerError {
		t.Fatalf("failed apply: %d %s", res.Code, res.Body.String())
	}
	if got := readFile(t, path); got != dhcpFile {
		t.Fatalf("previous file not restored:\n%s", got)
	}
	netGuard.mu.Lock()
	defer netGuard.mu.Unlock()
	if netGuard.pending != nil {
		t.Fatal("a failed change is still waiting")
	}
}

// A change left waiting when the agent stopped is reverted when it starts.
func TestNetworkChangeLeftWaitingIsRevertedOnStart(t *testing.T) {
	useFakeSystem(t, false)
	path := networkdFile("eth0")
	if err := writeRootFile(path, "static"); err != nil {
		t.Fatal(err)
	}
	if err := savePending(&pendingNetwork{Iface: "eth0", RevertAt: time.Now().Add(-time.Second), HadFile: true, Previous: dhcpFile}); err != nil {
		t.Fatal(err)
	}
	resumePendingNetwork()
	deadline := time.Now().Add(5 * time.Second)
	for readFile(t, path) != dhcpFile {
		if time.Now().After(deadline) {
			t.Fatalf("not reverted:\n%s", readFile(t, path))
		}
		time.Sleep(10 * time.Millisecond)
	}
	// A pending file naming a path outside the folder is ignored.
	resetNetGuard()
	if err := savePending(&pendingNetwork{Iface: "../x", RevertAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
	resumePendingNetwork()
	netGuard.mu.Lock()
	defer netGuard.mu.Unlock()
	if netGuard.pending != nil {
		t.Fatal("took an invalid interface")
	}
}

// Confirm and revert through /execute.
func TestNetworkPendingActions(t *testing.T) {
	useFakeSystem(t, false)
	res := httptest.NewRecorder()
	handleNetworkPending(res, map[string]interface{}{"interface": "eth0"}, true)
	if res.Code != http.StatusNotFound {
		t.Fatalf("nothing waiting: %d", res.Code)
	}
	res = httptest.NewRecorder()
	handleNetworkPending(res, map[string]interface{}{"interface": "../eth0"}, true)
	if res.Code != http.StatusBadRequest {
		t.Fatalf("bad name: %d", res.Code)
	}
	if r := configure(t, static10); r.Code != http.StatusOK {
		t.Fatal(r.Body.String())
	}
	res = httptest.NewRecorder()
	handleNetworkPending(res, map[string]interface{}{"interface": "eth0"}, false)
	if res.Code != http.StatusOK {
		t.Fatalf("revert: %d %s", res.Code, res.Body.String())
	}
}
