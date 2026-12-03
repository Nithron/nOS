package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// A change to an interface's systemd-networkd file is kept only when nosd
// confirms it: someone at the new address, or still reaching nOS after the
// change, says so. Otherwise the agent puts the previous file back when the
// time runs out (pre-v1 found 131, D-16), the way the firewall does. The
// previous file and the deadline are written down before the change is
// applied, so an agent restart (or a crash) still reverts it.

var (
	// networkRevertAfter is how long a change waits to be confirmed.
	networkRevertAfter = 90 * time.Second
	// networkPendingFile holds the change waiting to be confirmed.
	networkPendingFile = "/var/lib/nos-agent/network-pending.json"
	// networkdActive says whether systemd-networkd runs the network.
	networkdActive = func(ctx context.Context) bool {
		_, err := systemCommand(ctx, "systemctl", "is-active", "--quiet", "systemd-networkd")
		return err == nil
	}
)

var (
	errNetworkBusy      = errors.New("another network change is waiting to be kept or reverted")
	errNoNetworkPending = errors.New("no network change is waiting")
)

// pendingNetwork is an applied change that is not yet confirmed.
type pendingNetwork struct {
	Iface    string    `json:"iface"`
	RevertAt time.Time `json:"revert_at"`
	// HadFile says a file was there before; Previous is its content.
	HadFile  bool   `json:"had_file"`
	Previous string `json:"previous,omitempty"`
}

type networkGuard struct {
	mu      sync.Mutex
	pending *pendingNetwork
	timer   *time.Timer
}

var netGuard networkGuard

func networkdFile(iface string) string {
	return filepath.Join(networkdDir, fmt.Sprintf("10-%s.network", iface))
}

// networkdConfig is the interface's systemd-networkd file for n.
func networkdConfig(n networkSettings) string {
	var b []byte
	b = fmt.Appendf(b, "[Match]\nName=%s\n\n[Network]\n", n.iface)
	if n.dhcp {
		b = append(b, "DHCP=yes\n"...)
		return string(b)
	}
	for _, a := range n.addrs {
		b = fmt.Appendf(b, "Address=%s\n", a)
	}
	if n.gateway != "" {
		b = fmt.Appendf(b, "Gateway=%s\n", n.gateway)
	}
	for _, d := range n.dns {
		b = fmt.Appendf(b, "DNS=%s\n", d)
	}
	return string(b)
}

// reloadNetworkd makes systemd-networkd read its files again and apply them
// to the interface (only that one).
func reloadNetworkd(ctx context.Context, iface string) error {
	return runSteps(ctx,
		[]string{"networkctl", "reload"},
		[]string{"networkctl", "reconfigure", iface})
}

// apply writes the interface's new file and applies it, the previous one
// kept until the change is confirmed or reverted.
func (g *networkGuard) apply(ctx context.Context, n networkSettings) (*pendingNetwork, error) {
	if !n.dhcp && len(n.addrs) == 0 {
		return nil, &errStep{step: "configure " + n.iface, err: errors.New("a static configuration needs an address")}
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.pending != nil {
		return nil, errNetworkBusy
	}
	path := networkdFile(n.iface)
	p := &pendingNetwork{Iface: n.iface, RevertAt: time.Now().Add(networkRevertAfter).UTC()}
	switch prev, err := os.ReadFile(path); {
	case err == nil:
		p.HadFile, p.Previous = true, string(prev)
	case !errors.Is(err, os.ErrNotExist):
		return nil, &errStep{step: "read " + path, err: err}
	}
	// Written down first: if the agent stops from here on, it reverts when
	// it starts again.
	if err := savePending(p); err != nil {
		return nil, &errStep{step: "save the previous network settings", err: err}
	}
	if err := writeRootFile(path, networkdConfig(n)); err != nil {
		g.restoreLocked(ctx, p)
		return nil, &errStep{step: "write " + path, err: err}
	}
	if err := reloadNetworkd(ctx, n.iface); err != nil {
		g.restoreLocked(ctx, p)
		return nil, err
	}
	g.armLocked(p)
	return p, nil
}

// armLocked starts the countdown to revert p.
func (g *networkGuard) armLocked(p *pendingNetwork) {
	g.pending = p
	g.timer = time.AfterFunc(time.Until(p.RevertAt), func() { g.revert(p) })
}

// confirm keeps the waiting change on iface.
func (g *networkGuard) confirm(iface string) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.pending == nil || g.pending.Iface != iface {
		return errNoNetworkPending
	}
	g.timer.Stop()
	g.pending, g.timer = nil, nil
	if err := os.Remove(networkPendingFile); err != nil && !errors.Is(err, os.ErrNotExist) {
		return &errStep{step: "remove " + networkPendingFile, err: err}
	}
	log.Printf("nos-agent: network change on %s kept", iface)
	return nil
}

// revertNow puts the previous settings back before the time runs out.
func (g *networkGuard) revertNow(iface string) error {
	g.mu.Lock()
	p := g.pending
	g.mu.Unlock()
	if p == nil || p.Iface != iface {
		return errNoNetworkPending
	}
	g.revert(p)
	return nil
}

// revert puts p's previous file back, unless p was confirmed meanwhile.
func (g *networkGuard) revert(p *pendingNetwork) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.pending != p {
		return
	}
	if g.timer != nil {
		g.timer.Stop()
	}
	g.pending, g.timer = nil, nil
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	g.restoreLocked(ctx, p)
	log.Printf("nos-agent: network change on %s not confirmed; previous settings restored", p.Iface)
}

// restoreLocked writes p's previous file (or removes the new one), applies
// it and forgets p.
func (g *networkGuard) restoreLocked(ctx context.Context, p *pendingNetwork) {
	path := networkdFile(p.Iface)
	var err error
	if p.HadFile {
		err = writeRootFile(path, p.Previous)
	} else if err = os.Remove(path); errors.Is(err, os.ErrNotExist) {
		err = nil
	}
	if err != nil {
		// The pending file stays, so the next start tries again.
		log.Printf("nos-agent: cannot restore %s: %v", path, err)
		return
	}
	if err := reloadNetworkd(ctx, p.Iface); err != nil {
		log.Printf("nos-agent: restoring the network on %s: %v", p.Iface, err)
	}
	if err := os.Remove(networkPendingFile); err != nil && !errors.Is(err, os.ErrNotExist) {
		log.Printf("nos-agent: remove %s: %v", networkPendingFile, err)
	}
}

func savePending(p *pendingNetwork) error {
	b, err := json.Marshal(p)
	if err != nil {
		return err
	}
	return writeRootFileMode(networkPendingFile, string(b), 0o600)
}

// resumePendingNetwork picks up a change left waiting when the agent
// stopped: it is reverted when its time runs out, at once if it has.
func resumePendingNetwork() {
	b, err := os.ReadFile(networkPendingFile)
	if errors.Is(err, os.ErrNotExist) {
		return
	}
	var p pendingNetwork
	if err == nil {
		err = json.Unmarshal(b, &p)
	}
	if err == nil && !validIfaceName(p.Iface) {
		err = fmt.Errorf("invalid interface %q", p.Iface)
	}
	if err != nil {
		log.Printf("nos-agent: ignoring %s: %v", networkPendingFile, err)
		return
	}
	netGuard.mu.Lock()
	defer netGuard.mu.Unlock()
	if netGuard.pending != nil {
		return
	}
	log.Printf("nos-agent: a network change on %s is waiting; reverted at %s unless confirmed", p.Iface, p.RevertAt.Format(time.RFC3339))
	netGuard.armLocked(&p)
}

// configureNetworkd applies n through systemd-networkd, to be confirmed.
func configureNetworkd(ctx context.Context, n networkSettings) (*pendingNetwork, error) {
	return netGuard.apply(ctx, n)
}

// handleNetworkPending confirms ("keep") or reverts the waiting change.
func handleNetworkPending(w http.ResponseWriter, params map[string]interface{}, keep bool) {
	iface, _ := params["interface"].(string)
	if !validIfaceName(iface) {
		writeErr(w, http.StatusBadRequest, "invalid interface name")
		return
	}
	var err error
	if keep {
		err = netGuard.confirm(iface)
	} else {
		err = netGuard.revertNow(iface)
	}
	if errors.Is(err, errNoNetworkPending) {
		writeErr(w, http.StatusNotFound, err.Error())
		return
	}
	answerSettings(w, err)
}
