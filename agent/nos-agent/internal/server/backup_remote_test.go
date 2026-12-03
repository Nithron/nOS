package server

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseRemoteList(t *testing.T) {
	got := parseRemoteList("family/20261203-180000-daily\nfamily/20261202-180000-daily\nmedia/20261203-180000-manual\n" +
		"family/not-a-snapshot\n../20261203-180000-x\nfamily\n\nweird dir/20261203-180000-x\n")
	want := []remoteSnapshot{
		{"family", "20261203-180000-daily"}, {"family", "20261202-180000-daily"}, {"media", "20261203-180000-manual"},
	}
	if len(got) != len(want) {
		t.Fatalf("got %+v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %+v", got)
		}
	}
}

func TestListLocalDestination(t *testing.T) {
	dest := t.TempDir()
	for _, p := range []string{"family/20261203-180000-daily", "family/20261202-180000-daily", "media/20261201-090000-manual", "family/notes"} {
		if err := os.MkdirAll(filepath.Join(dest, p), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	list, err := listRemoteSnapshots(backupRemote{Target: "local", Path: dest})
	if err != nil || len(list) != 3 || list[0] != (remoteSnapshot{"family", "20261203-180000-daily"}) {
		t.Fatalf("%+v %v", list, err)
	}
	if list, err := listRemoteSnapshots(backupRemote{Target: "local", Path: filepath.Join(dest, "none")}); err != nil || len(list) != 0 {
		t.Fatalf("a missing folder: %+v %v", list, err)
	}
	for _, bad := range []backupRemote{{Target: "local", Path: "/"}, {Target: "local", Path: "/x/../etc"}, {Target: "ssh", Host: "-oProxyCommand=x", User: "u", Port: 22, Path: "/b"}, {Target: "ftp", Path: "/b"}} {
		if _, err := listRemoteSnapshots(bad); err == nil {
			t.Errorf("accepted %+v", bad)
		}
	}
}

// The receive pipeline, run with stub btrfs and ssh that record their
// arguments: each value arrives whole, nothing in it runs as shell code.
func TestReceiveCommandPipeline(t *testing.T) {
	bin, logs := t.TempDir(), t.TempDir()
	for _, name := range []string{"btrfs", "ssh"} {
		logf := filepath.Join(logs, name+"-$$")
		stub := "#!/bin/sh\nf=" + logf + "\nprintf '%s' " + name + " > $f\nfor a in \"$@\"; do printf ' [%s]' \"$a\" >> $f; done\necho >> $f\ncat >/dev/null\n"
		if err := os.WriteFile(filepath.Join(bin, name), []byte(stub), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	into := filepath.Join(t.TempDir(), "family")
	if err := os.MkdirAll(into, 0o755); err != nil {
		t.Fatal(err)
	}
	req := BackupReceiveRequest{
		backupRemote: backupRemote{Target: "ssh", Host: "backup.lan", Port: 2222, User: "nos", Key: "id_ed25519", Path: "/backups"},
		Job:          "job-12345678", Share: "family", Name: "20261203-180000-daily", Into: into,
	}
	cmd := receiveCommand(req)
	i := slicesIndex(cmd, "-c")
	c := exec.Command("/bin/bash", append([]string{"-o", "pipefail", "-c"}, cmd[i+1:]...)...)
	c.Env = []string{"PATH=" + bin + ":/usr/bin:/bin"}
	if out, err := c.CombinedOutput(); err != nil {
		t.Fatalf("pipeline: %v %s", err, out)
	}
	var all strings.Builder
	entries, _ := os.ReadDir(logs)
	for _, e := range entries {
		b, _ := os.ReadFile(filepath.Join(logs, e.Name()))
		all.Write(b)
	}
	got := all.String()
	for _, want := range []string{
		"[-p] [2222] [-i] [/etc/nos/backup/keys/id_ed25519] [--] [nos@backup.lan] [btrfs send /backups/family/20261203-180000-daily]",
		"btrfs [receive] [" + into + "/.snapshots]",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in\n%s", want, got)
		}
	}
}

func TestReceiveRequestValidation(t *testing.T) {
	ok := BackupReceiveRequest{backupRemote: backupRemote{Target: "local", Path: "/mnt/usb/backups"}, Job: "job-12345678", Share: "family", Name: "20261203-180000-daily", Into: "/srv/pool/family"}
	for _, bad := range []BackupReceiveRequest{
		func() BackupReceiveRequest { r := ok; r.Name = "../../etc"; return r }(),
		func() BackupReceiveRequest { r := ok; r.Share = ".."; return r }(),
		func() BackupReceiveRequest { r := ok; r.Into = "/etc"; return r }(),
		func() BackupReceiveRequest { r := ok; r.Path = "/x; reboot"; return r }(),
		func() BackupReceiveRequest { r := ok; r.Job = "x"; return r }(),
	} {
		if bad.validate() == "" {
			t.Errorf("accepted %+v", bad)
		}
	}
}
