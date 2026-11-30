package server

import (
	"context"
	"os/exec"
	"time"
)

// Time limits for the commands nos-agent runs (pre-v1 #53: most had none,
// so a hung btrfs, smartctl or docker held the request, and nosd's, for
// ever). Every command goes through boundedCommand, directly or through
// the run helpers; TestEveryCommandHasATimeLimit keeps it so.
const (
	// quickTimeout: reading state (systemctl is-active and show, stat, id,
	// dpkg-query, journalctl, pdbedit, hostname, nft).
	quickTimeout = 30 * time.Second
	// slowTimeout: changing units and accounts (systemctl reload, restart
	// and stop, systemd-run, useradd, smbpasswd, exportfs, wg-quick), and
	// SMART reads, which a failing disk can stall.
	slowTimeout = 2 * time.Minute
	// diskTimeout: btrfs work and mounting.
	diskTimeout = 10 * time.Minute
	// longTimeout: pulling and starting apps, app snapshots, and the share
	// permission walks over every file of a share.
	longTimeout = time.Hour
	// killGrace bounds the wait for a command's output after it ended or
	// was killed, in case a child it left keeps the output open.
	killGrace = 10 * time.Second
)

// boundedCommand is exec.CommandContext with a deadline timeout from now (an
// earlier deadline of ctx stays). The caller calls cancel once the command
// has finished.
func boundedCommand(ctx context.Context, timeout time.Duration, name string, args ...string) (*exec.Cmd, context.CancelFunc) {
	cctx, cancel := context.WithTimeout(ctx, timeout)
	cmd := exec.CommandContext(cctx, name, args...)
	cmd.WaitDelay = killGrace
	return cmd, cancel
}

// runCombined runs a command within timeout and returns its output and
// errors together. Not tied to a request: a change runs to its end, or to
// its limit, even if nosd hangs up.
func runCombined(timeout time.Duration, name string, args ...string) ([]byte, error) {
	cmd, cancel := boundedCommand(context.Background(), timeout, name, args...)
	defer cancel()
	return cmd.CombinedOutput()
}

// runOutput is runCombined with the standard output only.
func runOutput(timeout time.Duration, name string, args ...string) ([]byte, error) {
	cmd, cancel := boundedCommand(context.Background(), timeout, name, args...)
	defer cancel()
	return cmd.Output()
}

// runQuiet runs a command within timeout for its exit status.
func runQuiet(timeout time.Duration, name string, args ...string) error {
	cmd, cancel := boundedCommand(context.Background(), timeout, name, args...)
	defer cancel()
	return cmd.Run()
}
