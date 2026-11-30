package server

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const importUUID = "0f6c3a52-8b1e-4f0e-9c1a-2b3c4d5e6f70"

func importPool(body string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	handlePoolImport(rec, httptest.NewRequest(http.MethodPost, "/v1/pools/import", bytes.NewBufferString(body)))
	return rec
}

func TestPoolImportMountsThenAddsTheFstabLine(t *testing.T) {
	h := newFakeHost(t, "")
	h.outputs["blkid -U"] = "/dev/sdb"
	h.outputs["blkid -s TYPE"] = "btrfs"
	rec := importPool(`{"uuid":"` + importUUID + `","mountpoint":"/mnt/nos-import-test","mount_options":"noatime,compress=zstd:3"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	want := []string{
		"blkid -U " + importUUID,
		"blkid -s TYPE -o value /dev/sdb",
		"mount -t btrfs -o noatime,compress=zstd:3,nosuid,nodev UUID=" + importUUID + " /mnt/nos-import-test",
		"btrfs subvolume create /mnt/nos-import-test/data",
		"btrfs subvolume create /mnt/nos-import-test/snaps",
		"btrfs subvolume create /mnt/nos-import-test/apps",
	}
	if strings.Join(h.ran, "|") != strings.Join(want, "|") {
		t.Fatalf("ran %v\nwant %v", h.ran, want)
	}
	fstab, _ := os.ReadFile(filepath.Join(h.etc, "fstab"))
	if string(fstab) != "UUID="+importUUID+" /mnt/nos-import-test btrfs noatime,compress=zstd:3,nosuid,nodev,nofail 0 0\n" {
		t.Fatalf("fstab: %q", fstab)
	}
}

// A failed mount leaves /etc/fstab alone (the line used to be written first).
func TestPoolImportFailedMountWritesNothing(t *testing.T) {
	h := newFakeHost(t, "")
	h.outputs["blkid -U"] = "/dev/sdb"
	h.outputs["blkid -s TYPE"] = "btrfs"
	h.fail = "mount "
	if rec := importPool(`{"uuid":"` + importUUID + `","mountpoint":"/mnt/nos-import-test"}`); rec.Code != http.StatusInternalServerError {
		t.Fatalf("status %d", rec.Code)
	}
	if _, err := os.Stat(filepath.Join(h.etc, "fstab")); !os.IsNotExist(err) {
		t.Fatal("fstab written although the mount failed")
	}
}

func TestPoolImportRefuses(t *testing.T) {
	h := newFakeHost(t, "")
	h.outputs["blkid -U"] = "/dev/sdb"
	h.outputs["blkid -s TYPE"] = "ext4"
	for _, c := range []struct {
		body string
		code int
	}{
		{`{"uuid":"not-a-uuid","mountpoint":"/mnt/p"}`, 400},
		{`{"uuid":"` + importUUID + `","mountpoint":"/etc"}`, 400},
		{`{"uuid":"` + importUUID + `","mountpoint":"/mnt/../etc"}`, 400},
		{`{"uuid":"` + importUUID + `","mountpoint":"/mnt/p","mount_options":"suid"}`, 400},
		{`{"uuid":"` + importUUID + `","mountpoint":"/mnt/p"}`, 400}, // ext4, not btrfs
	} {
		if rec := importPool(c.body); rec.Code != c.code {
			t.Errorf("%s: status %d, want %d", c.body, rec.Code, c.code)
		}
	}
	for _, r := range h.ran {
		if strings.HasPrefix(r, "mount") || strings.HasPrefix(r, "btrfs") {
			t.Fatalf("a refused import ran %s", r)
		}
	}
	// Already in fstab.
	if err := os.WriteFile(filepath.Join(h.etc, "fstab"), []byte("UUID="+importUUID+" /mnt/old btrfs nofail 0 0\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	h.outputs["blkid -s TYPE"] = "btrfs"
	if rec := importPool(`{"uuid":"` + importUUID + `","mountpoint":"/mnt/p"}`); rec.Code != http.StatusConflict {
		t.Fatalf("a pool already in fstab: status %d", rec.Code)
	}
}
