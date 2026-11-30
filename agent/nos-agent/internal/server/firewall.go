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

// firewallCommand runs nft; tests replace it.
var firewallCommand = func(ctx context.Context, args ...string) (string, error) {
	out, err := exec.CommandContext(ctx, "nft", args...).CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

// firewallPersistPath is what nos-firewall.service loads at boot
// (deploy/firewall/nos-firewall-load); firewallDir keeps the pending script.
var (
	firewallPersistPath = "/etc/nftables.d/nos.nft"
	firewallDir         = "/etc/nos/firewall"
)

var (
	// nft statements that reach outside nOS's own table: include reads any
	// file (and nft -c echoes its lines in the error), "flush ruleset" wipes
	// Docker's tables too.
	nftForbidden = regexp.MustCompile(`(?i)(^|[\s;{])(include|flush\s+ruleset)\b`)
	nftQuoted    = regexp.MustCompile(`"[^"\n]*"`)
	nftTableRef  = regexp.MustCompile(`(?i)\btable\s+(\S+)\s+(\S+)`)
	nftObjectRef = regexp.MustCompile(`(?i)\b(?:add|insert|create|replace|delete|destroy|flush|reset)\s+(?:rule|chain|set|map|element|counter|quota|flowtable|limit|ct)\s+(\S+)\s+(\S+)`)
)

// checkNosRuleset accepts a script that changes table inet nos only (what
// nosd's firewall renders), nothing else of the host's rules.
func checkNosRuleset(text string) error {
	text = nftQuoted.ReplaceAllString(text, `""`) // rule comments are data
	if nftForbidden.MatchString(text) {
		return errors.New("the ruleset may not include files or flush the whole ruleset")
	}
	for _, re := range []*regexp.Regexp{nftTableRef, nftObjectRef} {
		for _, m := range re.FindAllStringSubmatch(text, -1) {
			if strings.ToLower(m[1]) != "inet" || m[2] != "nos" {
				return fmt.Errorf("the ruleset may change table inet nos only, not %s %s", m[1], m[2])
			}
		}
	}
	return nil
}

// handleFirewallApply replaces nOS's table (table inet nos) with the given
// script and, with persist, saves it for nos-firewall.service to load at
// boot. nft -f is one transaction: a script that fails changes nothing (the
// old code then re-applied a full "nft list ruleset", which duplicated every
// rule). Persisting no longer enables Debian's nftables.service, whose
// nftables.conf starts with "flush ruleset" and wiped nOS's and Docker's
// rules.
func handleFirewallApply(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var body struct {
		RulesetText string `json:"ruleset_text"`
		Persist     bool   `json:"persist"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 256<<10)).Decode(&body); err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			writeErr(w, http.StatusRequestEntityTooLarge, "ruleset too large")
			return
		}
		writeErr(w, http.StatusBadRequest, "invalid json")
		return
	}
	if body.RulesetText == "" {
		writeErr(w, http.StatusBadRequest, "ruleset_text required")
		return
	}
	if len(body.RulesetText) > 200*1024 {
		writeErr(w, http.StatusRequestEntityTooLarge, "ruleset too large")
		return
	}
	if strings.ContainsAny(body.RulesetText, "`\x00") || strings.Contains(body.RulesetText, "$(") {
		writeErr(w, http.StatusBadRequest, "ruleset contains forbidden characters")
		return
	}
	if err := checkNosRuleset(body.RulesetText); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	pendingPath := filepath.Join(firewallDir, "pending.nft")
	if err := os.MkdirAll(firewallDir, 0o750); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := writeRootFileMode(pendingPath, body.RulesetText, 0o600); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	if out, err := firewallCommand(ctx, "-c", "-f", pendingPath); err != nil {
		writeErr(w, http.StatusBadRequest, "the ruleset doesn't load: "+truncate(out, 2000))
		return
	}
	if out, err := firewallCommand(ctx, "-f", pendingPath); err != nil {
		writeErr(w, http.StatusInternalServerError, "nft apply failed (nothing changed): "+truncate(out, 2000))
		return
	}
	if body.Persist {
		if err := writeRootFileMode(firewallPersistPath, body.RulesetText, 0o644); err != nil {
			writeErr(w, http.StatusInternalServerError, "applied, but not saved for the next boot: "+err.Error())
			return
		}
	}
	logAuthPriv(fmt.Sprintf("firewall applied; persist=%v", body.Persist))
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// handleFirewallRuleset returns the kernel's current ruleset (`nft list
// ruleset`, `?json=1` for -j); nosd can't read it as the nos user.
func handleFirewallRuleset(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	// ?table=nos lists only nOS's table (inet nos); without it, the whole
	// ruleset.
	args := []string{"list", "ruleset"}
	if t := r.URL.Query().Get("table"); t != "" {
		if t != "nos" {
			writeErr(w, http.StatusBadRequest, "only table nos")
			return
		}
		args = []string{"list", "table", "inet", "nos"}
	}
	if r.URL.Query().Get("json") == "1" {
		args = append([]string{"-j"}, args...)
	}
	out, err := runOutput(quickTimeout, "nft", args...)
	if err != nil {
		if len(args) > 2 && args[1] == "table" {
			// No table yet: nothing to list.
			writeJSON(w, http.StatusOK, map[string]string{"ruleset": ""})
			return
		}
		writeErr(w, http.StatusInternalServerError, "nft list ruleset failed")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"ruleset": string(out)})
}
