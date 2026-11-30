package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// AgentRequest represents a request to execute an action
type AgentRequest struct {
	Action string                 `json:"Action"`
	Params map[string]interface{} `json:"Params"`
}

// handleExecute handles the /execute endpoint for system configuration
func handleExecute(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	var req AgentRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json")
		return
	}

	switch req.Action {
	case "system.hostname.set":
		handleSetHostname(w, req.Params)
	case "system.timezone.set":
		handleSetTimezone(w, req.Params)
	case "system.ntp.set", "system.ntp.configure":
		handleSetNTP(w, req.Params)
	case "system.network.configure", "network.interface.configure":
		handleConfigureNetwork(w, req.Params)
	default:
		writeErr(w, http.StatusBadRequest, fmt.Sprintf("unknown action: %s", req.Action))
	}
}

func handleSetHostname(w http.ResponseWriter, params map[string]interface{}) {
	hostname, ok := params["hostname"].(string)
	if !ok || hostname == "" {
		writeErr(w, http.StatusBadRequest, "hostname required")
		return
	}
	// It is written to /etc/hostname and /etc/hosts: reject anything that is
	// not a plain host name (a newline would add arbitrary hosts entries).
	if !validHostname(hostname) {
		writeErr(w, http.StatusBadRequest, "invalid hostname")
		return
	}

	// Set hostname using hostnamectl
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	cmd := exec.CommandContext(ctx, "hostnamectl", "set-hostname", hostname)
	if _, err := cmd.CombinedOutput(); err != nil {
		// Fallback: write directly to /etc/hostname
		if err := os.WriteFile("/etc/hostname", []byte(hostname+"\n"), 0644); err != nil {
			writeErr(w, http.StatusInternalServerError, fmt.Sprintf("failed to set hostname: %v", err))
			return
		}
		// Also try to set it immediately
		_ = runQuiet(quickTimeout, "hostname", hostname)
	}

	// Update /etc/hosts
	hostsPath := "/etc/hosts"
	hostsData, _ := os.ReadFile(hostsPath)
	lines := strings.Split(string(hostsData), "\n")
	newLines := []string{}

	for _, line := range lines {
		if strings.Contains(line, "127.0.1.1") {
			newLines = append(newLines, fmt.Sprintf("127.0.1.1\t%s", hostname))
		} else {
			newLines = append(newLines, line)
		}
	}

	_ = os.WriteFile(hostsPath, []byte(strings.Join(newLines, "\n")), 0644)

	writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "result": "success"})
}

func handleSetTimezone(w http.ResponseWriter, params map[string]interface{}) {
	timezone, ok := params["timezone"].(string)
	if !ok || timezone == "" {
		writeErr(w, http.StatusBadRequest, "timezone required")
		return
	}

	// A zoneinfo name ("Europe/Brussels", "UTC"), and a zoneinfo file. It
	// took any path: "../../../etc/shadow" passed the check, and the fallback
	// pointed /etc/localtime at it.
	tzPath, err := zoneinfoFile(timezone)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}

	// Set timezone using timedatectl
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	cmd := exec.CommandContext(ctx, "timedatectl", "set-timezone", timezone)
	if _, err := cmd.CombinedOutput(); err != nil {
		// Fallback: create symlink manually
		_ = os.Remove("/etc/localtime")
		if err := os.Symlink(tzPath, "/etc/localtime"); err != nil {
			writeErr(w, http.StatusInternalServerError, fmt.Sprintf("failed to set timezone: %v", err))
			return
		}
		// Also write to /etc/timezone
		_ = os.WriteFile("/etc/timezone", []byte(timezone+"\n"), 0644)
	}

	writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "result": "success"})
}

// Seams for the NTP and network settings; tests replace them.
var (
	systemCommand = func(ctx context.Context, name string, args ...string) ([]byte, error) {
		return exec.CommandContext(ctx, name, args...).CombinedOutput()
	}
	hasCommand = func(name string) bool {
		_, err := exec.LookPath(name)
		return err == nil
	}
	networkdDir  = "/etc/systemd/network"
	timesyncdDir = "/etc/systemd/timesyncd.conf.d"
)

// errStep is a failed step of a settings change: the answer says which one
// and why (pre-v1 #55: every step's error was dropped and the answer was
// always "success").
type errStep struct {
	step string
	out  string
	err  error
}

func (e *errStep) Error() string {
	if e.out != "" {
		return fmt.Sprintf("%s failed: %s", e.step, e.out)
	}
	return fmt.Sprintf("%s failed: %v", e.step, e.err)
}

// runSteps runs each command in order and stops at the first that fails.
func runSteps(ctx context.Context, steps ...[]string) error {
	for _, s := range steps {
		if out, err := systemCommand(ctx, s[0], s[1:]...); err != nil {
			return &errStep{step: strings.Join(s, " "), out: strings.TrimSpace(string(out)), err: err}
		}
	}
	return nil
}

// writeSetting writes a configuration file, its folder made if missing.
func writeSetting(path, content string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return &errStep{step: "create " + filepath.Dir(path), err: err}
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		return &errStep{step: "write " + path, err: err}
	}
	return nil
}

func answerSettings(w http.ResponseWriter, err error) {
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "result": "success"})
}

func handleSetNTP(w http.ResponseWriter, params map[string]interface{}) {
	enabled, _ := params["enabled"].(bool)
	servers, _ := params["servers"].([]interface{})
	var serverList []string
	for _, s := range servers {
		str, ok := s.(string)
		if !ok || !validNTPServer(str) {
			writeErr(w, http.StatusBadRequest, "invalid NTP server")
			return
		}
		serverList = append(serverList, str)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	answerSettings(w, setNTP(ctx, enabled, serverList))
}

func setNTP(ctx context.Context, enabled bool, servers []string) error {
	if !enabled {
		return runSteps(ctx,
			[]string{"timedatectl", "set-ntp", "false"},
			[]string{"systemctl", "stop", "systemd-timesyncd"})
	}
	if err := runSteps(ctx, []string{"timedatectl", "set-ntp", "true"}); err != nil {
		return err
	}
	if len(servers) > 0 {
		conf := "[Time]\nNTP=" + strings.Join(servers, " ") + "\n"
		if err := writeSetting(filepath.Join(timesyncdDir, "nos.conf"), conf); err != nil {
			return err
		}
	}
	return runSteps(ctx, []string{"systemctl", "restart", "systemd-timesyncd"})
}

// networkSettings is a validated interface configuration.
type networkSettings struct {
	iface   string
	dhcp    bool
	addrs   []string
	gateway string
	dns     []string
}

func handleConfigureNetwork(w http.ResponseWriter, params map[string]interface{}) {
	n := networkSettings{
		// One "address/prefix" string (what nosd sends) or a list of them.
		addrs: stringOrList(params["ipv4_address"]),
	}
	n.iface, _ = params["interface"].(string)
	n.dhcp, _ = params["dhcp"].(bool)
	n.gateway, _ = params["ipv4_gateway"].(string)
	dnsServers, _ := params["dns"].([]interface{})

	if n.iface == "" {
		writeErr(w, http.StatusBadRequest, "interface name required")
		return
	}
	// iface becomes part of a file path and every value ends up in a config
	// file or command line: validate all of them.
	if !validIfaceName(n.iface) {
		writeErr(w, http.StatusBadRequest, "invalid interface name")
		return
	}
	if !n.dhcp {
		for _, a := range n.addrs {
			if !validIPv4CIDR(a) {
				writeErr(w, http.StatusBadRequest, "invalid ipv4_address (want address/prefix)")
				return
			}
		}
		if n.gateway != "" && !validIP(n.gateway) {
			writeErr(w, http.StatusBadRequest, "invalid ipv4_gateway")
			return
		}
	}
	for _, d := range dnsServers {
		str, ok := d.(string)
		if !ok || !validIP(str) {
			writeErr(w, http.StatusBadRequest, "invalid dns server")
			return
		}
		n.dns = append(n.dns, str)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	switch {
	case hasCommand("nmcli"):
		answerSettings(w, configureNetworkManager(ctx, n))
	case hasCommand("systemctl"):
		answerSettings(w, configureNetworkd(ctx, n))
	default:
		answerSettings(w, configureIP(ctx, n))
	}
}

// configureNetworkManager changes the connection active on the interface.
// NetworkManager names connections its own way ("Wired connection 1"); it
// was assumed to carry the interface's name (pre-v1 #55).
func configureNetworkManager(ctx context.Context, n networkSettings) error {
	out, err := systemCommand(ctx, "nmcli", "-g", "GENERAL.CONNECTION", "device", "show", n.iface)
	conn := strings.TrimSpace(string(out))
	if err != nil || conn == "" {
		return &errStep{step: "find the NetworkManager connection on " + n.iface, out: strings.TrimSpace(string(out)), err: fmt.Errorf("no active connection on %s", n.iface)}
	}
	mod := []string{"nmcli", "con", "mod", conn}
	if n.dhcp {
		mod = append(mod, "ipv4.method", "auto", "ipv4.addresses", "", "ipv4.gateway", "", "ipv4.dns", "")
	} else if len(n.addrs) > 0 {
		mod = append(mod, "ipv4.method", "manual", "ipv4.addresses", strings.Join(n.addrs, ","), "ipv4.gateway", n.gateway, "ipv4.dns", strings.Join(n.dns, " "))
	} else {
		return &errStep{step: "configure " + n.iface, err: errors.New("a static configuration needs an address")}
	}
	return runSteps(ctx, mod, []string{"nmcli", "con", "up", conn})
}

// configureNetworkd writes the interface's systemd-networkd file and
// restarts systemd-networkd.
func configureNetworkd(ctx context.Context, n networkSettings) error {
	var b strings.Builder
	fmt.Fprintf(&b, "[Match]\nName=%s\n\n[Network]\n", n.iface)
	if n.dhcp {
		b.WriteString("DHCP=yes\n")
	} else {
		for _, a := range n.addrs {
			fmt.Fprintf(&b, "Address=%s\n", a)
		}
		if n.gateway != "" {
			fmt.Fprintf(&b, "Gateway=%s\n", n.gateway)
		}
		for _, d := range n.dns {
			fmt.Fprintf(&b, "DNS=%s\n", d)
		}
	}
	if err := writeSetting(filepath.Join(networkdDir, fmt.Sprintf("10-%s.network", n.iface)), b.String()); err != nil {
		return err
	}
	return runSteps(ctx, []string{"systemctl", "restart", "systemd-networkd"})
}

// configureIP sets the interface up with dhclient or ip, without a network
// manager.
func configureIP(ctx context.Context, n networkSettings) error {
	if n.dhcp {
		return runSteps(ctx, []string{"dhclient", "-r", n.iface}, []string{"dhclient", n.iface})
	}
	if len(n.addrs) == 0 {
		return &errStep{step: "configure " + n.iface, err: errors.New("a static configuration needs an address")}
	}
	steps := [][]string{{"ip", "link", "set", n.iface, "down"}, {"ip", "addr", "flush", "dev", n.iface}}
	for _, a := range n.addrs {
		steps = append(steps, []string{"ip", "addr", "add", a, "dev", n.iface})
	}
	steps = append(steps, []string{"ip", "link", "set", n.iface, "up"})
	if n.gateway != "" {
		steps = append(steps, []string{"ip", "route", "replace", "default", "via", n.gateway})
	}
	if err := runSteps(ctx, steps...); err != nil {
		return err
	}
	if len(n.dns) == 0 {
		return nil
	}
	var resolv strings.Builder
	for _, d := range n.dns {
		fmt.Fprintf(&resolv, "nameserver %s\n", d)
	}
	return writeSetting("/etc/resolv.conf", resolv.String())
}

var (
	zoneinfoDir = "/usr/share/zoneinfo"
	reTimezone  = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_+-]{0,30}(/[A-Za-z0-9_+-]{1,30}){0,2}$`)
)

// zoneinfoFile is the zoneinfo file of timezone: a name of letters, digits
// and _ + - in up to three parts, a regular file inside zoneinfoDir.
func zoneinfoFile(timezone string) (string, error) {
	if !reTimezone.MatchString(timezone) {
		return "", fmt.Errorf("invalid timezone: %q", timezone)
	}
	p := filepath.Join(zoneinfoDir, timezone)
	resolved, err := filepath.EvalSymlinks(p)
	if err != nil {
		return "", fmt.Errorf("unknown timezone: %s", timezone)
	}
	if rel, err := filepath.Rel(zoneinfoDir, resolved); err != nil || strings.HasPrefix(rel, "..") {
		return "", fmt.Errorf("unknown timezone: %s", timezone)
	}
	if info, err := os.Stat(resolved); err != nil || !info.Mode().IsRegular() {
		return "", fmt.Errorf("unknown timezone: %s", timezone)
	}
	return p, nil
}
