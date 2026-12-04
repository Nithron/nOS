package server

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"os"
	"regexp"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"

	"nos/backend/nosd/pkg/agentclient"
	"nos/backend/nosd/pkg/httpx"
)

// A change of an interface's address is kept only if someone still reaches
// nOS afterwards (pre-v1 found 131, D-16): the page that made the change
// confirms it, from the address it was on or from the new one, or the agent
// puts the previous settings back when the time runs out.
//
// The confirmation carries a one-time token the page made and sent with the
// change. The page needs no answer from nosd to know it: when the change
// takes away the address the browser used, the answer never arrives, and
// the new address has no session (the sign-in cookie belongs to the old
// one). nosd keeps only the token's hash, in memory: if nosd restarts, the
// change can't be confirmed and is reverted.

var reConfirmToken = regexp.MustCompile(`^[A-Za-z0-9_-]{32,128}$`)

// dhcpAddressWait is how long an apply waits for a DHCP address to report.
var dhcpAddressWait = 20 * time.Second

type networkPending struct {
	iface     string
	tokenHash [32]byte
	revertAt  time.Time
}

type networkConfirmer struct {
	mu      sync.Mutex
	pending *networkPending
}

// NetworkConfig is a change to an interface.
type NetworkConfig struct {
	DHCP        bool     `json:"dhcp"`
	IPv4Address string   `json:"ipv4_address,omitempty"`
	IPv4Gateway string   `json:"ipv4_gateway,omitempty"`
	DNS         []string `json:"dns,omitempty"`
	// ConfirmToken is made by the page; see above. Without one, nosd makes
	// it and answers with it.
	ConfirmToken string `json:"confirm_token,omitempty"`
}

// networkApplied is the answer to a change applied at once, with nothing to
// confirm: the agent's stack has no confirm step, or the agent is bypassed.
type networkApplied struct {
	Status string `json:"status"`
}

// networkChangePending is the answer to a change waiting to be confirmed
// (202). Its fields are in the order the map it replaced wrote them.
type networkChangePending struct {
	ConfirmToken string `json:"confirm_token"`
	Interface    string `json:"interface"`
	// IPv4Address is the interface's IPv4 addresses now, address/prefix.
	IPv4Address []string `json:"ipv4_address"`
	RevertAt    string   `json:"revert_at"`
	Status      string   `json:"status"`
}

// networkConfirmRequest is the body of POST /api/v1/network-confirm.
type networkConfirmRequest struct {
	Token string `json:"token"`
}

// networkChangeResult is the answer to keeping or reverting the waiting
// change.
type networkChangeResult struct {
	Interface string `json:"interface"`
	Status    string `json:"status"`
}

// networkPendingState says whether a change is waiting; Interface and
// RevertAt are there only when one is.
type networkPendingState struct {
	Interface string `json:"interface,omitempty"`
	Pending   bool   `json:"pending"`
	RevertAt  string `json:"revert_at,omitempty"`
}

func newConfirmToken() string {
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

func (h *SystemConfigHandler) ConfigureInterface(w http.ResponseWriter, r *http.Request) {
	ifaceName := chi.URLParam(r, "iface")

	var config NetworkConfig
	if err := json.NewDecoder(r.Body).Decode(&config); err != nil {
		respondError(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	if _, err := net.InterfaceByName(ifaceName); err != nil {
		respondError(w, http.StatusNotFound, "Interface not found")
		return
	}
	if !config.DHCP {
		if _, _, err := net.ParseCIDR(config.IPv4Address); err != nil {
			respondError(w, http.StatusBadRequest, "Invalid IP address format")
			return
		}
		if config.IPv4Gateway != "" && net.ParseIP(config.IPv4Gateway) == nil {
			respondError(w, http.StatusBadRequest, "Invalid gateway address")
			return
		}
	}
	for _, d := range config.DNS {
		if net.ParseIP(d) == nil {
			respondError(w, http.StatusBadRequest, "Invalid DNS server")
			return
		}
	}
	token := config.ConfirmToken
	if token == "" {
		token = newConfirmToken()
	} else if !reConfirmToken.MatchString(token) {
		respondError(w, http.StatusBadRequest, "Invalid confirm_token (32 to 128 letters, digits, - or _)")
		return
	}

	if os.Getenv("NOS_TEST_BYPASS_AGENT") == "1" {
		respondJSON(w, http.StatusOK, networkApplied{Status: "ok"})
		return
	}
	h.netConfirm.mu.Lock()
	busy := h.netConfirm.pending != nil && time.Now().Before(h.netConfirm.pending.revertAt)
	h.netConfirm.mu.Unlock()
	if busy {
		httpx.WriteTypedError(w, http.StatusConflict, "network.pending", "Another network change is waiting to be kept or reverted.", 0)
		return
	}

	req := AgentRequest{
		Action: "network.interface.configure",
		Params: map[string]interface{}{
			"interface":    ifaceName,
			"dhcp":         config.DHCP,
			"ipv4_address": config.IPv4Address,
			"ipv4_gateway": config.IPv4Gateway,
			"dns":          config.DNS,
		},
	}
	var resp struct {
		Status   string `json:"status"`
		RevertAt string `json:"revert_at"`
	}
	if err := h.agentClient.PostJSON(r.Context(), "/execute", req, &resp); err != nil {
		h.logger.Error().Err(err).Str("iface", ifaceName).Msg("Failed to configure interface")
		var he *agentclient.HTTPError
		if errors.As(err, &he) && he.Status == http.StatusConflict {
			httpx.WriteTypedError(w, http.StatusConflict, "network.pending", agentErrorMessage(err), 0)
			return
		}
		httpx.WriteTypedError(w, http.StatusInternalServerError, "network.configure_failed", agentErrorMessage(err), 0)
		return
	}
	if resp.Status != "pending" {
		// A stack without the confirm step (NetworkManager, plain ip).
		respondJSON(w, http.StatusOK, networkApplied{Status: "ok"})
		return
	}
	revertAt, err := time.Parse(time.RFC3339, resp.RevertAt)
	if err != nil {
		revertAt = time.Now().Add(90 * time.Second)
	}
	h.netConfirm.mu.Lock()
	h.netConfirm.pending = &networkPending{iface: ifaceName, tokenHash: sha256.Sum256([]byte(token)), revertAt: revertAt}
	h.netConfirm.mu.Unlock()
	h.logger.Info().Str("iface", ifaceName).Time("revert_at", revertAt).Msg("network change applied, waiting to be confirmed")

	addrs := interfaceIPv4(ifaceName)
	if config.DHCP {
		// Tell the page the address the DHCP server gave, if it comes soon.
		for deadline := time.Now().Add(dhcpAddressWait); len(addrs) == 0 && time.Now().Before(deadline); {
			time.Sleep(500 * time.Millisecond)
			addrs = interfaceIPv4(ifaceName)
		}
	}
	respondJSON(w, http.StatusAccepted, networkChangePending{
		Status:       "pending",
		Interface:    ifaceName,
		RevertAt:     revertAt.UTC().Format(time.RFC3339),
		ConfirmToken: token,
		IPv4Address:  addrs,
	})
}

// interfaceIPv4 is the interface's IPv4 addresses, address/prefix.
func interfaceIPv4(name string) []string {
	out := []string{}
	iface, err := net.InterfaceByName(name)
	if err != nil {
		return out
	}
	addrs, _ := iface.Addrs()
	for _, a := range addrs {
		if ipnet, ok := a.(*net.IPNet); ok && ipnet.IP.To4() != nil {
			out = append(out, ipnet.String())
		}
	}
	return out
}

// ConfirmNetwork keeps the waiting change. No session: the token is the
// proof (see above).
func (h *SystemConfigHandler) ConfirmNetwork(w http.ResponseWriter, r *http.Request) {
	var body networkConfirmRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body); err != nil || !reConfirmToken.MatchString(body.Token) {
		httpx.WriteTypedError(w, http.StatusBadRequest, "network.confirm.invalid", "Invalid token.", 0)
		return
	}
	h.netConfirm.mu.Lock()
	defer h.netConfirm.mu.Unlock()
	p := h.netConfirm.pending
	if p == nil {
		httpx.WriteTypedError(w, http.StatusNotFound, "network.confirm.none", "No network change is waiting.", 0)
		return
	}
	sum := sha256.Sum256([]byte(body.Token))
	if subtle.ConstantTimeCompare(sum[:], p.tokenHash[:]) != 1 {
		httpx.WriteTypedError(w, http.StatusForbidden, "network.confirm.mismatch", "This token is not for the waiting change.", 0)
		return
	}
	if time.Now().After(p.revertAt) {
		h.netConfirm.pending = nil
		httpx.WriteTypedError(w, http.StatusGone, "network.confirm.expired", "Too late: the previous settings are back.", 0)
		return
	}
	h.keepPendingLocked(w, r, p)
}

// KeepNetwork keeps the waiting change for a signed-in admin: reaching nOS
// with a session is as good a proof as the token (the page may have been
// reloaded and lost it).
func (h *SystemConfigHandler) KeepNetwork(w http.ResponseWriter, r *http.Request) {
	h.netConfirm.mu.Lock()
	defer h.netConfirm.mu.Unlock()
	p := h.netConfirm.pending
	if p == nil {
		httpx.WriteTypedError(w, http.StatusNotFound, "network.confirm.none", "No network change is waiting.", 0)
		return
	}
	if time.Now().After(p.revertAt) {
		h.netConfirm.pending = nil
		httpx.WriteTypedError(w, http.StatusGone, "network.confirm.expired", "Too late: the previous settings are back.", 0)
		return
	}
	h.keepPendingLocked(w, r, p)
}

// keepPendingLocked tells the agent to keep p (netConfirm.mu held).
func (h *SystemConfigHandler) keepPendingLocked(w http.ResponseWriter, r *http.Request, p *networkPending) {
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	req := AgentRequest{Action: "network.interface.confirm", Params: map[string]interface{}{"interface": p.iface}}
	if err := h.agentClient.PostJSON(ctx, "/execute", req, nil); err != nil {
		var he *agentclient.HTTPError
		if errors.As(err, &he) && he.Status == http.StatusNotFound {
			// The agent has reverted it already.
			h.netConfirm.pending = nil
			httpx.WriteTypedError(w, http.StatusGone, "network.confirm.expired", "Too late: the previous settings are back.", 0)
			return
		}
		h.logger.Error().Err(err).Msg("network confirm")
		httpx.WriteTypedError(w, http.StatusInternalServerError, "network.confirm.failed", agentErrorMessage(err), 0)
		return
	}
	h.netConfirm.pending = nil
	h.logger.Info().Str("iface", p.iface).Msg("network change kept")
	respondJSON(w, http.StatusOK, networkChangeResult{Status: "kept", Interface: p.iface})
}

// RevertNetwork puts the previous settings back now.
func (h *SystemConfigHandler) RevertNetwork(w http.ResponseWriter, r *http.Request) {
	h.netConfirm.mu.Lock()
	defer h.netConfirm.mu.Unlock()
	p := h.netConfirm.pending
	if p == nil || time.Now().After(p.revertAt) {
		h.netConfirm.pending = nil
		httpx.WriteTypedError(w, http.StatusNotFound, "network.confirm.none", "No network change is waiting.", 0)
		return
	}
	req := AgentRequest{Action: "network.interface.revert", Params: map[string]interface{}{"interface": p.iface}}
	if err := h.agentClient.PostJSON(r.Context(), "/execute", req, nil); err != nil {
		var he *agentclient.HTTPError
		if !errors.As(err, &he) || he.Status != http.StatusNotFound {
			httpx.WriteTypedError(w, http.StatusInternalServerError, "network.revert_failed", agentErrorMessage(err), 0)
			return
		}
	}
	h.netConfirm.pending = nil
	respondJSON(w, http.StatusOK, networkChangeResult{Status: "reverted", Interface: p.iface})
}

// PendingNetwork says whether a change is waiting, and until when (not its
// token: only the page that made the change has it).
func (h *SystemConfigHandler) PendingNetwork(w http.ResponseWriter, r *http.Request) {
	h.netConfirm.mu.Lock()
	defer h.netConfirm.mu.Unlock()
	p := h.netConfirm.pending
	if p == nil || time.Now().After(p.revertAt) {
		h.netConfirm.pending = nil
		respondJSON(w, http.StatusOK, networkPendingState{Pending: false})
		return
	}
	respondJSON(w, http.StatusOK, networkPendingState{
		Pending:   true,
		Interface: p.iface,
		RevertAt:  p.revertAt.UTC().Format(time.RFC3339),
	})
}
