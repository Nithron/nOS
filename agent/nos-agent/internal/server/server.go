package server

import (
	"encoding/json"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

const SocketPath = "/run/nos-agent.sock"

// Start creates the unix socket listener and serves the HTTP API.
func Start() error {
	if err := mustBeRoot(); err != nil {
		return err
	}

	if err := os.MkdirAll(filepath.Dir(SocketPath), 0o755); err != nil {
		return fmt.Errorf("mkdir socket dir: %w", err)
	}
	_ = os.Remove(SocketPath)

	l, err := net.Listen("unix", SocketPath)
	if err != nil {
		return fmt.Errorf("listen unix: %w", err)
	}
	// Only root and the nos service account may connect: root:nos 0660, plus
	// a peer-credential check on every request (see peercred.go).
	acc := lookupServiceAccount("nos")
	if runtime.GOOS != "windows" {
		if acc.gid >= 0 {
			if err := os.Chown(SocketPath, 0, acc.gid); err != nil {
				// e.g. a unit without CAP_CHOWN; nosd won't be able to connect
				log.Printf("nos-agent: cannot give group nos access to %s: %v", SocketPath, err)
			}
		}
		if err := os.Chmod(SocketPath, 0o660); err != nil {
			return fmt.Errorf("chmod socket: %w", err)
		}
	}

	// init prometheus registry
	initMetrics()
	// A network change left waiting is reverted on time.
	resumePendingNetwork()

	srv := &http.Server{
		Handler:           requirePeer(acc, buildMux()),
		ConnContext:       withPeerCred,
		ReadHeaderTimeout: 10 * time.Second,
		// Requests are small; a client stalled sending one is cut off, and an
		// idle connection closed (pre-v1 #53). A running handler's context
		// is not affected. No WriteTimeout: a handler runs as long as its
		// commands' limits (command.go), and the app log stream until nosd
		// closes it.
		ReadTimeout: time.Minute,
		IdleTimeout: 2 * time.Minute,
	}
	return srv.Serve(l)
}

// buildMux constructs the HTTP handler with all routes registered.
func buildMux() http.Handler {
	mux := http.NewServeMux()
	// System configuration endpoint
	mux.HandleFunc("/execute", handleExecute)
	// Storage endpoints
	mux.HandleFunc("/v1/pools/create", handlePoolCreate)
	mux.HandleFunc("/v1/pools/destroy", handlePoolDestroy)
	mux.HandleFunc("/v1/btrfs/mount", handleBtrfsMount)
	mux.HandleFunc("/v1/btrfs/balance/status", handleBtrfsBalanceStatus)
	mux.HandleFunc("/v1/btrfs/replace/status", handleBtrfsReplaceStatus)
	mux.HandleFunc("/v1/service/reload", handleServiceReload)
	mux.HandleFunc("/v1/service/restart", handleServiceRestart)
	mux.HandleFunc("/v1/journal", handleJournal)
	mux.HandleFunc("/v1/apps/op", handleAppOp)
	mux.HandleFunc("/v1/firewall/apply", handleFirewallApply)
	mux.HandleFunc("/v1/firewall/ruleset", handleFirewallRuleset)
	mux.HandleFunc("/v1/wireguard/apply", handleWireGuardApply)
	mux.HandleFunc("/v1/caddy/public-site", handlePublicSite)
	mux.HandleFunc("/v1/wireguard/status", handleWireGuardStatus)
	mux.HandleFunc("/v1/schedules/apply", handleSchedulesApply)
	mux.HandleFunc("/v1/fs/mkdir", handleFSMkdir)
	mux.HandleFunc("/v1/run", handleRun)
	mux.HandleFunc("/v1/pools/import", handlePoolImport)
	mux.HandleFunc("/v1/apps/logs", handleAppLogsFollow)
	mux.HandleFunc("/v1/btrfs/scrub/start", handleBtrfsScrubStart)
	mux.HandleFunc("/v1/btrfs/scrub/status", handleBtrfsScrubStatus)
	mux.HandleFunc("/v1/btrfs/health", handleBtrfsHealth)
	mux.HandleFunc("/v1/acme/dns", handleAcmeDNS)
	mux.HandleFunc("/v1/acme/status", handleAcmeStatus)
	mux.HandleFunc("/v1/acme/certificate", handleAcmeCertificate)
	mux.HandleFunc("/v1/btrfs/scrub/cancel", handleBtrfsScrubCancel)
	mux.HandleFunc("/v1/btrfs/balance/start", handleBtrfsBalanceStart)
	mux.HandleFunc("/v1/btrfs/balance/cancel", handleBtrfsBalanceCancel)
	mux.HandleFunc("/v1/btrfs/subvolumes", handleBtrfsSubvolumes)
	mux.HandleFunc("/v1/btrfs/usage", handleBtrfsUsage)
	mux.HandleFunc("/v1/smb/user-create", handleSMBUserCreate)
	mux.HandleFunc("/v1/smb/user-delete", handleSMBUserDelete)
	mux.HandleFunc("/v1/smb/users", handleSMBUsersList)
	mux.HandleFunc("/v1/shares/apply", handleSharesApply)
	mux.HandleFunc("/v1/shares/usage", handleShareUsage)
	mux.HandleFunc("/v1/snapshot/create", handleSnapshotCreate)
	mux.HandleFunc("/v1/snapshot/list", handleSnapshotList)
	mux.HandleFunc("/v1/snapshot/rollback", handleSnapshotRollback)
	mux.HandleFunc("/v1/snapshot/delete", handleSnapshotDelete)
	mux.HandleFunc("/v1/snapshot/files", handleSnapshotFiles)
	mux.HandleFunc("/v1/snapshot/nested", handleSnapshotNested)
	mux.HandleFunc("/v1/backup/send", handleBackupSend)
	mux.HandleFunc("/v1/backup/status", handleBackupStatus)
	mux.HandleFunc("/v1/backup/remote/list", handleBackupRemoteList)
	mux.HandleFunc("/v1/backup/receive", handleBackupReceive)
	mux.HandleFunc("/v1/backup/rclone/remote", handleRcloneRemote)
	mux.HandleFunc("/v1/backup/rclone/list", handleRcloneList)
	mux.HandleFunc("/v1/backup/rclone/send", handleRcloneSend)
	mux.HandleFunc("/v1/backup/rclone/receive", handleRcloneReceive)
	mux.HandleFunc("/v1/updates/plan", handleUpdatesPlan)
	mux.HandleFunc("/v1/updates/apply", handleUpdatesApply)
	mux.HandleFunc("/v1/updates/status", handleUpdatesStatus)
	mux.HandleFunc("/v1/updates/keep", handleUpdatesKeep)
	mux.HandleFunc("/v1/updates/keep/delete", handleUpdatesKeepDelete)
	mux.HandleFunc("/v1/updates/revert", handleUpdatesRevert)
	mux.HandleFunc("/v1/updates/revert/status", handleUpdatesRevertStatus)
	mux.HandleFunc("/v1/updates/health", handleUpdatesHealth)
	mux.HandleFunc("/v1/updates/channel", handleUpdatesChannel)
	mux.HandleFunc("/v1/pools/options", handlePoolOptions)
	mux.HandleFunc("/v1/smart", handleSmartSummary)
	mux.HandleFunc("/v1/smart/test", handleSmartTest)
	// Prometheus metrics on the same unix socket
	mux.Handle("/metrics", metricsHandler())
	return mux
}

type PlanResponse struct {
	Plan []string `json:"plan"`
}

type ErrorResponse struct {
	Error string `json:"error"`
}

type ServiceReloadRequest struct {
	Name string `json:"name"`
}

func handleServiceReload(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var req ServiceReloadRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json")
		return
	}
	switch strings.ToLower(req.Name) {
	case "smb", "smbd":
		if out, err := runCombined(slowTimeout, "systemctl", "reload", "smbd"); err != nil {
			writeErr(w, http.StatusInternalServerError, fmt.Sprintf("reload smbd failed: %s", string(out)))
			return
		}
		writeJSON(w, http.StatusOK, PlanResponse{Plan: []string{"systemctl reload smbd"}})
		return
	case "nfs":
		if out, err := runCombined(slowTimeout, "exportfs", "-ra"); err != nil {
			writeErr(w, http.StatusInternalServerError, fmt.Sprintf("exportfs -ra failed: %s", string(out)))
			return
		}
		writeJSON(w, http.StatusOK, PlanResponse{Plan: []string{"exportfs -ra"}})
		return
	case "nosd":
		// After nosd's own state was restored (update rollback). --no-block:
		// the reply goes out before systemd stops the caller.
		if out, err := runCombined(slowTimeout, "systemctl", "restart", "--no-block", "nosd"); err != nil {
			writeErr(w, http.StatusInternalServerError, fmt.Sprintf("restart nosd failed: %s", string(out)))
			return
		}
		writeJSON(w, http.StatusOK, PlanResponse{Plan: []string{"systemctl restart nosd"}})
		return
	default:
		writeErr(w, http.StatusBadRequest, "service not allowed")
		return
	}
}

func quoteAll(items []string) []string {
	res := make([]string, len(items))
	for i, v := range items {
		res[i] = shellQuote(v)
	}
	return res
}

func shellQuote(s string) string {
	if s == "" {
		return "''"
	}
	return "'" + strings.ReplaceAll(s, "'", "'\\''") + "'"
}

func writeErr(w http.ResponseWriter, code int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(ErrorResponse{Error: msg})
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

// umask and root checks are handled in OS-specific files

// Mount
type BtrfsMountRequest struct {
	Target       string `json:"target"`
	UUIDOrDevice string `json:"uuid_or_device"`
}

func handleBtrfsMount(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if runtime.GOOS == "windows" {
		writeErr(w, http.StatusNotImplemented, "not supported on windows")
		return
	}
	var req BtrfsMountRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json")
		return
	}
	if req.Target == "" || req.UUIDOrDevice == "" {
		writeErr(w, http.StatusBadRequest, "missing fields")
		return
	}
	if !validPoolMountpoint(req.Target) || (!strings.HasPrefix(req.UUIDOrDevice, "UUID=") && !(validDevice(req.UUIDOrDevice) && isBlockDevice(req.UUIDOrDevice))) ||
		strings.ContainsAny(req.UUIDOrDevice, " \t\n,") {
		writeErr(w, http.StatusBadRequest, "target: a path below /srv or /mnt; source: UUID=… or /dev/…")
		return
	}
	_ = os.MkdirAll(req.Target, 0o755)
	args := []string{"-t", "btrfs", "-o", "noatime,compress=zstd:3,nosuid,nodev", req.UUIDOrDevice, req.Target}
	out, err := runCombined(diskTimeout, "mount", args...)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, fmt.Sprintf("mount failed: %s", string(out)))
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"ok": "true"})
}

// Snapshot
