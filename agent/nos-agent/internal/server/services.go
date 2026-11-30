package server

// POST /v1/journal and /v1/service/restart: nosd runs as nos, which can read
// no system journal and restart no service, so it asks the agent, for the
// units below only (pre-v1 #27, #28).

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os/exec"
	"strings"
)

const (
	journalDefaultLines = 200
	journalMaxLines     = 2000
)

// journalUnits are the units whose journal nosd may read; nos-app@<id> too.
var journalUnits = map[string]bool{
	"nosd": true, "nos-agent": true, "caddy": true, "smbd": true, "nmbd": true,
	"nfs-server": true, "avahi-daemon": true, "docker": true, "nftables": true,
	"nos-firewall": true, "nos-certgen": true, "wg-quick@wg0": true,
}

// restartUnits are the services nosd may restart: never nosd (the API would
// stop answering) or the agent (it would end this request).
var restartUnits = map[string]bool{
	"caddy": true, "smbd": true, "nmbd": true, "nfs-server": true,
	"avahi-daemon": true, "docker": true, "wg-quick@wg0": true,
}

// serviceCmd runs journalctl and systemctl (tests replace it).
var serviceCmd = func(name string, args ...string) ([]byte, error) {
	return exec.Command(name, args...).CombinedOutput()
}

type journalRequest struct {
	Unit  string `json:"unit"`
	Lines int    `json:"lines"`
}

type serviceRestartRequest struct {
	Unit string `json:"unit"`
}

func journalAllowed(unit string) bool {
	if journalUnits[unit] {
		return true
	}
	id, ok := strings.CutPrefix(unit, "nos-app@")
	return ok && reAppID.MatchString(id)
}

func handleJournal(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var req journalRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json")
		return
	}
	if !journalAllowed(req.Unit) {
		writeErr(w, http.StatusBadRequest, fmt.Sprintf("no journal for unit %q", req.Unit))
		return
	}
	lines := req.Lines
	if lines <= 0 {
		lines = journalDefaultLines
	}
	lines = min(lines, journalMaxLines)
	out, err := serviceCmd("journalctl", "-u", req.Unit+".service", "-n", fmt.Sprint(lines), "--no-pager", "-o", "short-iso")
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "journalctl: "+strings.TrimSpace(string(out)))
		return
	}
	var kept []string
	for _, line := range strings.Split(string(out), "\n") {
		if line != "" && !strings.HasPrefix(line, "-- ") {
			kept = append(kept, line)
		}
	}
	if kept == nil {
		kept = []string{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"unit": req.Unit, "lines": kept})
}

func handleServiceRestart(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var req serviceRestartRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json")
		return
	}
	if !restartUnits[req.Unit] {
		writeErr(w, http.StatusBadRequest, fmt.Sprintf("unit %q can't be restarted from nOS", req.Unit))
		return
	}
	if out, err := serviceCmd("systemctl", "restart", req.Unit+".service"); err != nil {
		writeErr(w, http.StatusInternalServerError, "systemctl restart: "+strings.TrimSpace(string(out)))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"unit": req.Unit, "restarted": true})
}
