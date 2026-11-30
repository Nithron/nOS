package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

// /v1/run runs only the btrfs commands pool device changes need, with clean
// paths and plain flags.
func TestRunAllowsOnlyPoolBtrfsCommands(t *testing.T) {
	allowed := [][]string{
		{"filesystem", "usage", "/srv/pool/p1"},
		{"device", "add", "/dev/sdc", "/srv/pool/p1"},
		{"device", "add", "-f", "/dev/sdc", "/srv/pool/p1"},
		{"device", "remove", "/dev/sdb", "/srv/pool/p1"},
		{"replace", "start", "/dev/sdb", "/dev/sdd", "/mnt/p1"},
		{"balance", "start", "-dconvert=raid1", "-mconvert=raid1", "/srv/pool/p1"},
		{"balance", "status", "/srv/pool/p1"},
	}
	for _, a := range allowed {
		if !allowedCommand("btrfs", a) {
			t.Errorf("refused btrfs %v", a)
		}
	}
	refused := []struct {
		cmd  string
		args []string
	}{
		{"mount", []string{"-t", "btrfs", "-o", "suid,dev", "/dev/sdb", "/srv/x"}},
		{"umount", []string{"/srv/x"}},
		{"wipefs", []string{"-a", "/dev/sda"}},
		{"mkfs.btrfs", []string{"-L", "x", "-d", "single", "-m", "single", "/dev/sda"}},
		{"cryptsetup", []string{"luksFormat", "/dev/sda"}},
		{"blkid", []string{"/dev/sda"}},
		{"btrfs", []string{"subvolume", "delete", "/srv/pool/p1/data"}},
		{"btrfs", []string{"filesystem", "usage", "/srv/../etc"}},
		{"btrfs", []string{"filesystem", "usage", "/etc"}},
		{"btrfs", []string{"device", "add", "/dev/../etc/shadow", "/srv/pool/p1"}},
		{"btrfs", []string{"balance", "start", "--x;reboot", "/srv/pool/p1"}},
		{"btrfs", []string{"balance", "start", "$(reboot)", "/srv/pool/p1"}},
	}
	for _, c := range refused {
		if allowedCommand(c.cmd, c.args) {
			t.Errorf("allowed %s %v", c.cmd, c.args)
		}
	}
}

// A device in use can't be added to a pool through /v1/run.
func TestRunRefusesAddingADeviceInUse(t *testing.T) {
	h := newFakeHost(t, "36 25 8:1 / / rw - ext4 /dev/sda1 rw\n")
	if err := os.MkdirAll(filepath.Join(h.etc, "sys", "sda", "sda1"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(h.etc, "sys", "sda", "sda1", "partition"), []byte("1"), 0o644); err != nil {
		t.Fatal(err)
	}
	body, _ := json.Marshal(RunRequest{Steps: []RunStep{{Cmd: "btrfs", Args: []string{"device", "add", "/dev/sda", "/srv/pool/p1"}}}})
	rec := httptest.NewRecorder()
	handleRun(rec, httptest.NewRequest(http.MethodPost, "/v1/run", bytes.NewReader(body)))
	if rec.Code != http.StatusConflict {
		t.Fatalf("adding the system disk: status %d %s", rec.Code, rec.Body)
	}
}
