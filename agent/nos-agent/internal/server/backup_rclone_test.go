package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func withRcloneHome(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	oldF, oldC, oldCmd := rcloneRemotesFile, rcloneConf, rcloneCommand
	rcloneRemotesFile, rcloneConf = filepath.Join(dir, "rclone-remotes.json"), filepath.Join(dir, "rclone.conf")
	rcloneCommand = func(stdin string, name string, args ...string) ([]byte, error) {
		if name == "rclone" && len(args) == 2 && args[0] == "obscure" {
			return []byte("OBSCURED(" + stdin + ")\n"), nil
		}
		return nil, nil
	}
	t.Cleanup(func() { rcloneRemotesFile, rcloneConf, rcloneCommand = oldF, oldC, oldCmd })
}

func postRemote(body string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	handleRcloneRemote(rec, httptest.NewRequest(http.MethodPost, "/v1/backup/rclone/remote", strings.NewReader(body)))
	return rec
}

// A remote is the backend wrapped in a crypt remote whose keys nOS makes
// once: the first answer carries them for the admin to keep, root-only
// files hold them, secrets are stored obscured.
func TestRcloneRemoteConfig(t *testing.T) {
	withRcloneHome(t)
	rec := postRemote(`{"name":"cloud","label":"Office cloud","backend":"webdav","path":"nos","params":{"url":"https://dav.example.com","user":"alex","pass":"s3cret"}}`)
	if rec.Code != 200 {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	var ans struct{ Recovery string }
	_ = json.Unmarshal(rec.Body.Bytes(), &ans)
	for _, want := range []string{`nOS recovery text for the backup destination "Office cloud", given on `, "Crypt password: ", "docs/backup/cloud-recovery.md",
		"[nos-recovery-base]\ntype = webdav\nurl = https://dav.example.com\nuser = alex\n", "remote = nos-recovery-base:nos\n", "password = OBSCURED("} {
		if !strings.Contains(ans.Recovery, want) {
			t.Errorf("recovery text lacks %q:\n%s", want, ans.Recovery)
		}
	}
	if strings.Contains(ans.Recovery, "s3cret") {
		t.Fatal("the service password is in the recovery text")
	}
	conf, _ := os.ReadFile(rcloneConf)
	for _, want := range []string{"[cloud-base]\ntype = webdav\n", "pass = OBSCURED(s3cret)", "[cloud]\ntype = crypt\nremote = cloud-base:nos\n"} {
		if !strings.Contains(string(conf), want) {
			t.Errorf("missing %q in\n%s", want, conf)
		}
	}
	if strings.Contains(string(conf), "s3cret\n") {
		t.Fatal("a secret in the clear")
	}
	for _, f := range []string{rcloneConf, rcloneRemotesFile} {
		if fi, _ := os.Stat(f); fi.Mode().Perm() != 0o600 {
			t.Errorf("%s: %v", f, fi.Mode().Perm())
		}
	}
	// Changed again: the keys stay, and aren't handed out again.
	before, _ := loadRcloneRemotes()
	rec = postRemote(`{"name":"cloud","backend":"webdav","path":"nos2","params":{"url":"https://dav.example.com"}}`)
	after, _ := loadRcloneRemotes()
	if rec.Code != 200 || strings.Contains(rec.Body.String(), "recovery") || after["cloud"].Password != before["cloud"].Password {
		t.Fatalf("second: %s", rec.Body)
	}
	for _, bad := range []string{
		`{"name":"Cloud!","backend":"s3","path":"b"}`,
		`{"name":"x","backend":"ftp","path":"b"}`,
		`{"name":"x","backend":"s3","path":"b/../c"}`,
		`{"name":"x","backend":"s3","path":"b","params":{"env_auth":"true"}}`,
		`{"name":"x","backend":"s3","path":"b","params":{"region":"a\nb = c"}}`,
		`{"name":"x","label":"a\nb","backend":"s3","path":"b"}`,
	} {
		if rec := postRemote(bad); rec.Code != 400 {
			t.Errorf("%s: %d", bad, rec.Code)
		}
	}
	if rec := postRemote(`{"name":"cloud","delete":true}`); rec.Code != 200 {
		t.Fatal("delete")
	}
	if r, _ := loadRcloneRemotes(); len(r) != 0 {
		t.Fatalf("still there: %v", r)
	}
}

func TestParseStreamList(t *testing.T) {
	got := parseStreamList("family/20261201-180000-daily.full.btrfs\nfamily/20261202-180000-daily.from-20261201-180000-daily.btrfs\nfamily/notes.txt\n../x.full.btrfs\n")
	if len(got) != 2 || got[0]["name"] != "20261201-180000-daily" || got[1]["parent"] != "20261201-180000-daily" {
		t.Fatalf("%v", got)
	}
}

func TestRcloneReceiveChain(t *testing.T) {
	ok := rcloneReceiveRequest{Job: "job-12345678", Remote: "cloud", Share: "family", Into: "/srv/pool/family", Files: []string{
		"20261201-180000-daily.full.btrfs", "20261202-180000-daily.from-20261201-180000-daily.btrfs", "20261203-180000-daily.from-20261202-180000-daily.btrfs"}}
	if msg := ok.validate(); msg != "" {
		t.Fatal(msg)
	}
	for _, files := range [][]string{
		{"20261202-180000-daily.from-20261201-180000-daily.btrfs"},
		{"20261201-180000-daily.full.btrfs", "20261203-180000-daily.from-20261202-180000-daily.btrfs"},
		{"20261201-180000-daily.full.btrfs", "20261201-180000-daily.full.btrfs"},
	} {
		bad := ok
		bad.Files = files
		if bad.validate() == "" {
			t.Errorf("accepted %v", files)
		}
	}
	// The pipeline with stubs: rclone cat each stream, btrfs receive it, the
	// ones on the way deleted once the next is in.
	bin, log := t.TempDir(), filepath.Join(t.TempDir(), "log")
	for _, name := range []string{"rclone", "btrfs"} {
		stub := "#!/bin/sh\necho \"" + name + " $*\" >> " + log + "\n[ \"$1\" = receive ] && cat >/dev/null\nexit 0\n"
		_ = os.WriteFile(filepath.Join(bin, name), []byte(stub), 0o755)
	}
	into := t.TempDir()
	req := ok
	req.Into = into
	cmd := rcloneReceiveCommand(req)
	i := slicesIndex(cmd, "-c")
	c := exec.Command("/bin/bash", append([]string{"-o", "pipefail", "-c"}, cmd[i+1:]...)...)
	c.Env = []string{"PATH=" + bin + ":/usr/bin:/bin"}
	if out, err := c.CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	b, _ := os.ReadFile(log)
	got := string(b)
	for _, want := range []string{
		"rclone --config " + rcloneConf + " cat cloud:family/20261201-180000-daily.full.btrfs",
		"btrfs subvolume delete " + into + "/.snapshots/20261201-180000-daily",
		"btrfs subvolume delete " + into + "/.snapshots/20261202-180000-daily",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in\n%s", want, got)
		}
	}
	if strings.Contains(got, "delete "+into+"/.snapshots/20261203-180000-daily") {
		t.Fatalf("deleted the target:\n%s", got)
	}
}

func TestRcloneSendFile(t *testing.T) {
	r := rcloneSendRequest{Job: "job-12345678", Remote: "cloud", Share: "family", Snapshot: "/srv/pool/family/.snapshots/20261202-180000-daily", Parent: "/srv/pool/family/.snapshots/20261201-180000-daily"}
	if r.validate() != "" || r.file() != "20261202-180000-daily.from-20261201-180000-daily.btrfs" {
		t.Fatalf("%s %s", r.validate(), r.file())
	}
	r.Parent = ""
	if r.file() != "20261202-180000-daily.full.btrfs" {
		t.Fatal(r.file())
	}
}
