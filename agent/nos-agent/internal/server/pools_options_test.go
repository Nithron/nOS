package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const poolMounted = "36 25 0:32 / /mnt/pool rw,relatime shared:1 - btrfs /dev/sdb rw\n"

const sampleFstab = `# /etc/fstab
UUID=1111 / ext4 errors=remount-ro 0 1
UUID=2222 /mnt/pool btrfs noatime,compress=zstd:3,nosuid,nodev,nofail 0 0
UUID=3333 /mnt/pool2 btrfs noatime,nofail 0 0
`

func poolOptionsCall(t *testing.T, body string) (*httptest.ResponseRecorder, poolOptionsResponse) {
	t.Helper()
	rec := httptest.NewRecorder()
	handlePoolOptions(rec, httptest.NewRequest(http.MethodPost, "/v1/pools/options", bytes.NewBufferString(body)))
	var resp poolOptionsResponse
	_ = json.Unmarshal(rec.Body.Bytes(), &resp)
	return rec, resp
}

func writeFstab(t *testing.T, h *fakeHost, content string) string {
	t.Helper()
	path := filepath.Join(h.etc, "fstab")
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestPoolOptionsRewritesOnlyThatPoolAndRemounts(t *testing.T) {
	h := newFakeHost(t, poolMounted)
	path := writeFstab(t, h, sampleFstab)

	rec, resp := poolOptionsCall(t, `{"mountpoint":"/mnt/pool","mount_options":"compress=zstd:6,noatime,ssd"}`)
	if rec.Code != http.StatusOK || !resp.Remounted {
		t.Fatalf("status %d remounted %v: %s", rec.Code, resp.Remounted, rec.Body)
	}
	got, _ := os.ReadFile(path)
	want := strings.Replace(sampleFstab,
		"UUID=2222 /mnt/pool btrfs noatime,compress=zstd:3,nosuid,nodev,nofail 0 0",
		"UUID=2222 /mnt/pool btrfs compress=zstd:6,noatime,ssd,nosuid,nodev,nofail 0 0", 1)
	if string(got) != want {
		t.Fatalf("fstab now:\n%s\nwant:\n%s", got, want)
	}
	if len(h.ran) != 1 || h.ran[0] != "mount -o remount,compress=zstd:6,noatime,ssd,nosuid,nodev /mnt/pool" {
		t.Fatalf("ran %v", h.ran)
	}
}

func TestPoolOptionsNotMountedOrRemountFailing(t *testing.T) {
	h := newFakeHost(t, "")
	writeFstab(t, h, sampleFstab)
	rec, resp := poolOptionsCall(t, `{"mountpoint":"/mnt/pool","mount_options":"noatime"}`)
	if rec.Code != http.StatusOK || resp.Remounted || resp.RemountNote == "" || len(h.ran) != 0 {
		t.Fatalf("not mounted: %d %+v ran %v", rec.Code, resp, h.ran)
	}

	h = newFakeHost(t, poolMounted)
	path := writeFstab(t, h, sampleFstab)
	h.fail = "mount -o remount"
	rec, resp = poolOptionsCall(t, `{"mountpoint":"/mnt/pool","mount_options":"noatime"}`)
	if rec.Code != http.StatusOK || resp.Remounted || !strings.Contains(resp.RemountNote, "next mount") {
		t.Fatalf("remount failing: %d %+v", rec.Code, resp)
	}
	// The fstab line has the new options, nosuid, nodev and nofail: the
	// next boot mounts it, and never with setuid programs or device files.
	if got, _ := os.ReadFile(path); !strings.Contains(string(got), "UUID=2222 /mnt/pool btrfs noatime,nosuid,nodev,nofail 0 0") {
		t.Fatalf("fstab:\n%s", got)
	}
}

func TestPoolOptionsRefuses(t *testing.T) {
	h := newFakeHost(t, poolMounted)
	path := writeFstab(t, h, sampleFstab)
	for _, body := range []string{
		`{"mountpoint":"/mnt/pool","mount_options":"noatime,suid"}`,
		`{"mountpoint":"/mnt/pool","mount_options":"dev"}`,
		`{"mountpoint":"/mnt/pool","mount_options":"subvol=/"}`,
		`{"mountpoint":"/mnt/pool","mount_options":"compress=lzo"}`,
		`{"mountpoint":"/mnt/pool","mount_options":"compress=zstd:99"}`,
		`{"mountpoint":"/mnt/pool","mount_options":"noatime\nUUID=x / ext4"}`,
		`{"mountpoint":"/mnt/pool","mount_options":""}`,
		`{"mountpoint":"/etc","mount_options":"noatime"}`,
		`{"mountpoint":"/mnt/../etc","mount_options":"noatime"}`,
	} {
		if rec, _ := poolOptionsCall(t, body); rec.Code != http.StatusBadRequest {
			t.Errorf("%s: status %d, want 400", body, rec.Code)
		}
	}
	if rec, _ := poolOptionsCall(t, `{"mountpoint":"/mnt/other","mount_options":"noatime"}`); rec.Code != http.StatusNotFound {
		t.Errorf("no fstab line: status %d, want 404", rec.Code)
	}
	if got, _ := os.ReadFile(path); string(got) != sampleFstab || len(h.ran) != 0 {
		t.Fatalf("a refused request changed something: ran %v\n%s", h.ran, got)
	}
}
