package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// The maintenance timers' schedules as one operation: nosd sends the
// calendars, the agent checks them and writes the fixed drop-ins, then
// reloads systemd and restarts the timers so the new schedule is in force.
// (nosd used to write them through /v1/fs/write, which let it write any file
// as root; the drop-ins added a second OnCalendar= instead of replacing the
// unit's, and nothing reloaded systemd, so a change only applied at the next
// boot, next to the old schedule.)

type schedulesApplyRequest struct {
	SmartScan  string `json:"smart_scan"`
	BtrfsScrub string `json:"btrfs_scrub"`
	// SmartTest is the SMART short self-test's schedule (F-2). Empty (an
	// older nosd): that timer is left as it is.
	SmartTest string `json:"smart_test,omitempty"`
}

// scheduleDropIns are the files this operation writes, and nothing else.
var scheduleDropIns = struct{ smart, scrub, test string }{
	smart: "/etc/systemd/system/nos-smart-scan.timer.d/override.conf",
	scrub: "/etc/systemd/system/nos-btrfs-scrub@.timer.d/override.conf",
	test:  "/etc/systemd/system/nos-smart-test.timer.d/override.conf",
}

// calendarRe: the characters of a systemd calendar expression ("Sun 03:00",
// "*-*-01..07 03:00", "weekly", "Mon,Fri *-*-* 02:30:00 UTC").
var calendarRe = regexp.MustCompile(`^[A-Za-z0-9 *:,./~_+-]{1,100}$`)

// scheduleCommand runs a command; tests replace it.
var scheduleCommand = func(ctx context.Context, name string, args ...string) (string, error) {
	out, err := exec.CommandContext(ctx, name, args...).CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

// validCalendar checks the expression's characters, then asks systemd.
func validCalendar(ctx context.Context, cal string) error {
	if !calendarRe.MatchString(cal) {
		return fmt.Errorf("%q: letters, digits, spaces and * : , . / ~ _ + - only", cal)
	}
	if out, err := scheduleCommand(ctx, "systemd-analyze", "calendar", cal); err != nil {
		if out == "" { // systemd-analyze itself failed (missing, not run)
			out = err.Error()
		}
		return fmt.Errorf("%q is not a systemd calendar: %s", cal, truncate(out, 200))
	}
	return nil
}

func handleSchedulesApply(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var req schedulesApplyRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	// In a fixed order: checked, written and restarted the same way each time.
	drops := []struct{ path, cal string }{{scheduleDropIns.smart, req.SmartScan}, {scheduleDropIns.scrub, req.BtrfsScrub}}
	timers := []string{"nos-smart-scan.timer", "nos-btrfs-scrub@*.timer"}
	if req.SmartTest != "" {
		drops = append(drops, struct{ path, cal string }{scheduleDropIns.test, req.SmartTest})
		timers = append(timers, "nos-smart-test.timer")
	}
	for _, d := range drops {
		if err := validCalendar(ctx, d.cal); err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
	}
	for _, d := range drops {
		// The empty OnCalendar= drops the unit's own schedule first.
		if err := writeRootFile(d.path, "[Timer]\nOnCalendar=\nOnCalendar="+d.cal+"\n"); err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
	}
	if out, err := scheduleCommand(ctx, "systemctl", "daemon-reload"); err != nil {
		writeErr(w, http.StatusInternalServerError, "systemctl daemon-reload: "+truncate(out, 300))
		return
	}
	// Running timers take the new schedule; stopped ones stay stopped.
	if out, err := scheduleCommand(ctx, "systemctl", append([]string{"try-restart"}, timers...)...); err != nil {
		writeErr(w, http.StatusInternalServerError, "restart the timers: "+truncate(out, 300))
		return
	}
	logAuthPriv("schedules.apply smart=" + req.SmartScan + " scrub=" + req.BtrfsScrub + " test=" + req.SmartTest)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// writeRootFile writes path (0644, root) atomically: a temporary file in the
// same folder, synced, then renamed over it. The folder is made if missing.
func writeRootFile(path, content string) error { return writeRootFileMode(path, content, 0o644) }

// writeRootFileMode is writeRootFile with the file's mode.
func writeRootFileMode(path, content string, mode os.FileMode) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".nos-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name()) // no-op once renamed
	if _, err := tmp.WriteString(content); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Chmod(mode); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		return err
	}
	return fsyncDir(dir)
}
