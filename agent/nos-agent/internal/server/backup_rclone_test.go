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
		if name == "ssh-keyscan" {
			return []byte("# files.example.com:22 SSH-2.0-OpenSSH_9.2\nfiles.example.com ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIExampleHostKey\n"), nil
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
	// The pipeline with stubs: rclone cat prints the stream's name, btrfs
	// receive makes a folder of that snapshot's name, a delete removes it.
	bin, log := t.TempDir(), filepath.Join(t.TempDir(), "log")
	stubs := map[string]string{
		"rclone": "echo \"rclone $*\" >> " + log + "\nf=\"$4\"; echo \"${f##*/}\"\n",
		"btrfs": "echo \"btrfs $*\" >> " + log + "\nif [ \"$1\" = receive ]; then read f; mkdir \"$2/${f%%.*}\"; fi\n" +
			"if [ \"$1\" = subvolume ] && [ \"$2\" = delete ]; then rmdir \"$3\"; fi\nexit 0\n",
	}
	for name, body := range stubs {
		_ = os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/bash\n"+body), 0o755)
	}
	run := func(req rcloneReceiveRequest) (string, error) {
		cmd := rcloneReceiveCommand(req)
		i := slicesIndex(cmd, "-c")
		c := exec.Command("/bin/bash", append([]string{"-o", "pipefail", "-c"}, cmd[i+1:]...)...)
		c.Env = []string{"PATH=" + bin + ":/usr/bin:/bin"}
		out, err := c.CombinedOutput()
		return string(out), err
	}
	into := t.TempDir()
	snaps := filepath.Join(into, ".snapshots")
	// The first snapshot of the chain is still here: it stays as it is.
	_ = os.MkdirAll(filepath.Join(snaps, "20261201-180000-daily", "mine"), 0o755)
	req := ok
	req.Into = into
	if out, err := run(req); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	b, _ := os.ReadFile(log)
	got := string(b)
	if !strings.Contains(got, "rclone --config "+rcloneConf+" cat cloud:family/20261203-180000-daily.from-20261202-180000-daily.btrfs") {
		t.Errorf("no cat of the target's stream:\n%s", got)
	}
	entries, _ := os.ReadDir(snaps)
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	if strings.Join(names, " ") != "20261201-180000-daily 20261203-180000-daily" {
		t.Fatalf(".snapshots holds %v:\n%s", names, got)
	}
	if _, err := os.Stat(filepath.Join(snaps, "20261201-180000-daily", "mine")); err != nil {
		t.Fatal("the snapshot that was here was touched")
	}
	// The target already here: refused, and nothing is left behind.
	if out, err := run(req); err == nil || !strings.Contains(out, "is already here") {
		t.Fatalf("received over a snapshot here: %v %s", err, out)
	}
	if strings.Contains(got, "cat cloud:family/20261201-180000-daily.full.btrfs") {
		t.Fatalf("received the snapshot that was here again:\n%s", got)
	}
	// Nothing here: the whole chain comes, and only the target stays; a
	// failure on the way leaves nothing it received.
	_ = os.RemoveAll(filepath.Join(snaps, "20261203-180000-daily"))
	_ = os.RemoveAll(filepath.Join(snaps, "20261201-180000-daily"))
	if out, err := run(req); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	entries, _ = os.ReadDir(snaps)
	if len(entries) != 1 || entries[0].Name() != "20261203-180000-daily" {
		t.Fatalf("after the whole chain: %v", entries)
	}
	_ = os.RemoveAll(filepath.Join(snaps, "20261203-180000-daily"))
	_ = os.WriteFile(filepath.Join(bin, "rclone"), []byte("#!/bin/bash\nf=\"$4\"; case \"$f\" in *20261203*) exit 1;; esac; echo \"${f##*/}\"\n"), 0o755)
	if _, err := run(req); err == nil {
		t.Fatal("a failing stream succeeded")
	}
	if entries, _ = os.ReadDir(snaps); len(entries) != 0 {
		t.Fatalf("a failed chain left %v", entries)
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

// An SFTP server's host key is read once and checked after that; a host
// that could be taken for an option never reaches ssh-keyscan.
func TestRcloneSFTPHostKey(t *testing.T) {
	withRcloneHome(t)
	rec := postRemote(`{"name":"files","backend":"sftp","path":"backups","params":{"host":"files.example.com","user":"alex","pass":"pw"}}`)
	if rec.Code != 200 {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	kh, err := os.ReadFile(knownHostsFile("files"))
	if err != nil || string(kh) != "files.example.com ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIExampleHostKey\n" {
		t.Fatalf("known_hosts: %q %v", kh, err)
	}
	if fi, _ := os.Stat(knownHostsFile("files")); fi.Mode().Perm() != 0o600 {
		t.Fatalf("known_hosts mode %v", fi.Mode().Perm())
	}
	conf, _ := os.ReadFile(rcloneConf)
	if !strings.Contains(string(conf), "[files-base]\ntype = sftp\nknown_hosts_file = "+knownHostsFile("files")+"\n") {
		t.Fatalf("no known_hosts_file in\n%s", conf)
	}
	for _, bad := range []string{
		`{"name":"x","backend":"sftp","path":"b","params":{"host":"-oProxyCommand=x"}}`,
		`{"name":"x","backend":"sftp","path":"b","params":{"host":"h","port":"22 -v"}}`,
		`{"name":"x","backend":"sftp","path":"b","params":{"user":"u"}}`,
		`{"name":"x","backend":"sftp","path":"b","params":{"host":"h","known_hosts_file":"/dev/null"}}`,
	} {
		if rec := postRemote(bad); rec.Code != 400 {
			t.Errorf("%s: %d", bad, rec.Code)
		}
	}
	// No key offered: refused, nothing kept.
	old := rcloneCommand
	rcloneCommand = func(stdin, name string, args ...string) ([]byte, error) {
		if name == "ssh-keyscan" {
			return nil, nil
		}
		return old(stdin, name, args...)
	}
	if rec := postRemote(`{"name":"other","backend":"sftp","path":"b","params":{"host":"10.0.0.9"}}`); rec.Code != 502 {
		t.Fatalf("no host key: %d %s", rec.Code, rec.Body)
	}
	if r, _ := loadRcloneRemotes(); len(r) != 1 {
		t.Fatalf("kept without a host key: %v", r)
	}
	rcloneCommand = old
	if rec := postRemote(`{"name":"files","delete":true}`); rec.Code != 200 {
		t.Fatal("delete")
	}
	if _, err := os.Stat(knownHostsFile("files")); !os.IsNotExist(err) {
		t.Fatal("the host key stayed after the remote went")
	}
}
