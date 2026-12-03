package server

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

// fakeSystem records the commands run and fails the ones in fail.
type fakeSystem struct {
	ran  []string
	fail map[string]bool
	out  map[string]string
}

func useFakeSystem(t *testing.T, haveNmcli bool) *fakeSystem {
	t.Helper()
	f := &fakeSystem{fail: map[string]bool{}, out: map[string]string{}}
	oldCmd, oldLook, oldNet, oldNTP := systemCommand, hasCommand, networkdDir, timesyncdDir
	oldPending := networkPendingFile
	t.Cleanup(func() {
		systemCommand, hasCommand, networkdDir, timesyncdDir = oldCmd, oldLook, oldNet, oldNTP
		networkPendingFile = oldPending
		resetNetGuard()
	})
	networkPendingFile = filepath.Join(t.TempDir(), "network-pending.json")
	resetNetGuard()
	systemCommand = func(_ context.Context, name string, args ...string) ([]byte, error) {
		line := strings.TrimSpace(name + " " + strings.Join(args, " "))
		f.ran = append(f.ran, line)
		if f.fail[line] {
			return []byte("boom"), errors.New("exit status 1")
		}
		return []byte(f.out[line]), nil
	}
	hasCommand = func(name string) bool { return name == "systemctl" || (haveNmcli && name == "nmcli") }
	networkdDir, timesyncdDir = t.TempDir(), filepath.Join(t.TempDir(), "timesyncd.conf.d")
	return f
}

// A failed step is the answer, not "success" (pre-v1 #55).
func TestNTPReportsAFailedStep(t *testing.T) {
	f := useFakeSystem(t, false)
	f.fail["systemctl restart systemd-timesyncd"] = true
	res := httptest.NewRecorder()
	handleSetNTP(res, map[string]interface{}{"enabled": true, "servers": []interface{}{"pool.ntp.org"}})
	if res.Code != http.StatusInternalServerError || !strings.Contains(res.Body.String(), "systemd-timesyncd") {
		t.Fatalf("restart failed: %d %s", res.Code, res.Body.String())
	}
	f.fail = map[string]bool{}
	res = httptest.NewRecorder()
	handleSetNTP(res, map[string]interface{}{"enabled": false})
	if res.Code != http.StatusOK {
		t.Fatalf("disable: %d %s", res.Code, res.Body.String())
	}
}

func TestNetworkReportsAFailedStep(t *testing.T) {
	f := useFakeSystem(t, false)
	f.fail["networkctl reconfigure eth0"] = true
	res := httptest.NewRecorder()
	handleConfigureNetwork(res, map[string]interface{}{"interface": "eth0", "dhcp": true})
	if res.Code != http.StatusInternalServerError || !strings.Contains(res.Body.String(), "networkctl reconfigure eth0") {
		t.Fatalf("restart failed: %d %s", res.Code, res.Body.String())
	}
}

// NetworkManager names connections its own way ("Wired connection 1"): the
// one on the interface is looked up, not assumed to be the interface's name.
func TestNetworkUsesTheInterfacesNetworkManagerConnection(t *testing.T) {
	f := useFakeSystem(t, true)
	f.fail["systemctl is-active --quiet systemd-networkd"] = true
	f.out["nmcli -g GENERAL.CONNECTION device show eth0"] = "Wired connection 1\n"
	res := httptest.NewRecorder()
	handleConfigureNetwork(res, map[string]interface{}{"interface": "eth0", "dhcp": false, "ipv4_address": "192.0.2.10/24", "ipv4_gateway": "192.0.2.1"})
	if res.Code != http.StatusOK {
		t.Fatalf("static: %d %s", res.Code, res.Body.String())
	}
	joined := strings.Join(f.ran, "\n")
	if !strings.Contains(joined, "nmcli con mod Wired connection 1 ipv4.method manual") || !strings.Contains(joined, "nmcli con up Wired connection 1") {
		t.Fatalf("commands:\n%s", joined)
	}
	if strings.Contains(joined, "con mod eth0") {
		t.Fatalf("used the interface name as the connection:\n%s", joined)
	}
	// No connection on the interface: said so.
	f.out = map[string]string{}
	res = httptest.NewRecorder()
	handleConfigureNetwork(res, map[string]interface{}{"interface": "eth0", "dhcp": true})
	if res.Code != http.StatusInternalServerError || !strings.Contains(res.Body.String(), "eth0") {
		t.Fatalf("no connection: %d %s", res.Code, res.Body.String())
	}
}
