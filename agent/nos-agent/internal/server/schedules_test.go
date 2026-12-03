package server

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// withScheduleHost points the drop-ins at a temporary folder and records the
// commands; systemd-analyze refuses "never".
func withScheduleHost(t *testing.T) (dir string, ran *[]string) {
	t.Helper()
	dir = t.TempDir()
	oldDrops, oldCmd := scheduleDropIns, scheduleCommand
	scheduleDropIns.smart = filepath.Join(dir, "nos-smart-scan.timer.d", "override.conf")
	scheduleDropIns.scrub = filepath.Join(dir, "nos-btrfs-scrub@.timer.d", "override.conf")
	scheduleDropIns.test = filepath.Join(dir, "nos-smart-test.timer.d", "override.conf")
	var calls []string
	scheduleCommand = func(_ context.Context, name string, args ...string) (string, error) {
		line := strings.Join(append([]string{name}, args...), " ")
		calls = append(calls, line)
		if strings.HasPrefix(line, "systemd-analyze calendar never") {
			return "Failed to parse calendar specification 'never'", errors.New("exit status 1")
		}
		return "", nil
	}
	t.Cleanup(func() { scheduleDropIns, scheduleCommand = oldDrops, oldCmd })
	return dir, &calls
}

func applySchedules(body string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	handleSchedulesApply(rec, httptest.NewRequest(http.MethodPost, "/v1/schedules/apply", bytes.NewBufferString(body)))
	return rec
}

func TestSchedulesApplyWritesTheDropInsAndReloads(t *testing.T) {
	_, ran := withScheduleHost(t)
	rec := applySchedules(`{"smart_scan":"Mon 04:00","btrfs_scrub":"*-*-01..07 05:00"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	for path, want := range map[string]string{
		scheduleDropIns.smart: "[Timer]\nOnCalendar=\nOnCalendar=Mon 04:00\n",
		scheduleDropIns.scrub: "[Timer]\nOnCalendar=\nOnCalendar=*-*-01..07 05:00\n",
	} {
		got, err := os.ReadFile(path)
		if err != nil || string(got) != want {
			t.Errorf("%s = %q (%v), want %q", path, got, err, want)
		}
		if info, _ := os.Stat(path); info.Mode().Perm() != 0o644 {
			t.Errorf("%s mode %v", path, info.Mode().Perm())
		}
	}
	want := []string{
		"systemd-analyze calendar Mon 04:00",
		"systemd-analyze calendar *-*-01..07 05:00",
		"systemctl daemon-reload",
		"systemctl try-restart nos-smart-scan.timer nos-btrfs-scrub@*.timer",
	}
	if strings.Join(*ran, "|") != strings.Join(want, "|") {
		t.Fatalf("ran %v, want %v", *ran, want)
	}
}

// The SMART self-test's schedule (F-2) is the third drop-in; an older nosd
// that sends none leaves that timer alone.
func TestSchedulesApplySetsTheSmartTest(t *testing.T) {
	_, ran := withScheduleHost(t)
	rec := applySchedules(`{"smart_scan":"Mon 04:00","btrfs_scrub":"weekly","smart_test":"Sat 02:00"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	if got, err := os.ReadFile(scheduleDropIns.test); err != nil || string(got) != "[Timer]\nOnCalendar=\nOnCalendar=Sat 02:00\n" {
		t.Fatalf("self-test drop-in %q (%v)", got, err)
	}
	if last := (*ran)[len(*ran)-1]; last != "systemctl try-restart nos-smart-scan.timer nos-btrfs-scrub@*.timer nos-smart-test.timer" {
		t.Fatalf("restarted: %s", last)
	}
	if rec := applySchedules(`{"smart_scan":"Mon 04:00","btrfs_scrub":"weekly","smart_test":"never"}`); rec.Code != http.StatusBadRequest {
		t.Fatalf("a bad self-test schedule: %d", rec.Code)
	}
}

func TestSchedulesApplyRefuses(t *testing.T) {
	dir, ran := withScheduleHost(t)
	for _, body := range []string{
		`{"smart_scan":"Sun 03:00\nExecStart=/bin/sh","btrfs_scrub":"weekly"}`,
		`{"smart_scan":"Sun 03:00","btrfs_scrub":"weekly;reboot"}`,
		`{"smart_scan":"","btrfs_scrub":"weekly"}`,
		`{"smart_scan":"never","btrfs_scrub":"weekly"}`,
		`not json`,
	} {
		if rec := applySchedules(body); rec.Code != http.StatusBadRequest {
			t.Errorf("%s: status %d", body, rec.Code)
		}
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 0 {
		t.Fatalf("a refused request wrote %v", entries)
	}
	for _, c := range *ran {
		if strings.HasPrefix(c, "systemctl") {
			t.Fatalf("a refused request ran %s", c)
		}
	}
}
