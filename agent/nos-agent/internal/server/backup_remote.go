package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// A backup destination's own snapshots (pre-v1 F-10, part b): listed from
// the destination itself (they were made up, item 34), and received back
// as a local snapshot of the share, which the restore dialog then opens.
// A destination holds <path>/<share>/<snapshot>.

var (
	reShareDir   = regexp.MustCompile(`^[A-Za-z0-9_-][A-Za-z0-9._-]{0,63}$`) // no leading dot: not . or ..
	reBackupSnap = regexp.MustCompile(`^\d{8}-\d{6}-[a-z0-9-]{1,64}$`)
)

// backupRemote is a destination as nosd sends it.
type backupRemote struct {
	Target string `json:"target"` // ssh, local
	Host   string `json:"host,omitempty"`
	Port   int    `json:"port,omitempty"`
	User   string `json:"user,omitempty"`
	Key    string `json:"key,omitempty"`
	Path   string `json:"path"`
}

func (d backupRemote) validate() string {
	if !reSafePath.MatchString(d.Path) || strings.Contains(d.Path, "..") || d.Path == "/" {
		return "invalid destination path"
	}
	switch d.Target {
	case "local":
		return ""
	case "ssh":
		switch {
		case !reHost.MatchString(d.Host) || strings.HasPrefix(d.Host, "-"):
			return "invalid host"
		case !reSSHUser.MatchString(d.User):
			return "invalid user"
		case d.Port < 1 || d.Port > 65535:
			return "invalid port"
		case d.Key != "" && !reKeyName.MatchString(d.Key):
			return "invalid key name"
		}
		return ""
	}
	return "target must be ssh or local"
}

// sshArgs: ssh's options, then the user@host; the remote command follows.
func (d backupRemote) sshArgs() []string {
	args := []string{"-o", "BatchMode=yes", "-o", "StrictHostKeyChecking=accept-new",
		"-o", "UserKnownHostsFile=/var/lib/nos/backup/known_hosts", "-p", strconv.Itoa(d.Port)}
	if d.Key != "" {
		args = append(args, "-i", filepath.Join(backupKeyDir, d.Key))
	}
	return append(args, "--", d.User+"@"+d.Host)
}

type remoteSnapshot struct {
	Share string `json:"share"`
	Name  string `json:"name"`
}

// parseRemoteList reads "share/name" lines (relative to the path), keeping
// only names nOS makes.
func parseRemoteList(out string) []remoteSnapshot {
	list := []remoteSnapshot{}
	for _, line := range strings.Split(out, "\n") {
		share, name, ok := strings.Cut(strings.TrimSpace(line), "/")
		if ok && reShareDir.MatchString(share) && reBackupSnap.MatchString(name) {
			list = append(list, remoteSnapshot{share, name})
		}
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].Share != list[j].Share {
			return list[i].Share < list[j].Share
		}
		return list[i].Name > list[j].Name // newest first
	})
	return list
}

func listRemoteSnapshots(d backupRemote) ([]remoteSnapshot, error) {
	if msg := d.validate(); msg != "" {
		return nil, fmt.Errorf("%s", msg)
	}
	if d.Target == "local" {
		shares, err := os.ReadDir(d.Path)
		if err != nil {
			if os.IsNotExist(err) {
				return []remoteSnapshot{}, nil
			}
			return nil, err
		}
		var b strings.Builder
		for _, sh := range shares {
			if !sh.IsDir() {
				continue
			}
			snaps, _ := os.ReadDir(filepath.Join(d.Path, sh.Name()))
			for _, sn := range snaps {
				if sn.IsDir() {
					fmt.Fprintf(&b, "%s/%s\n", sh.Name(), sn.Name())
				}
			}
		}
		return parseRemoteList(b.String()), nil
	}
	// The path is plain (reSafePath), so it is safe in the remote command.
	remote := "cd " + d.Path + " 2>/dev/null && find . -mindepth 2 -maxdepth 2 -type d -printf '%P\\n' || true"
	out, err := runOutput(slowTimeout, "ssh", append(d.sshArgs(), remote)...)
	if err != nil {
		return nil, fmt.Errorf("list %s on %s: %v", d.Path, d.Host, err)
	}
	return parseRemoteList(string(out)), nil
}

func handleBackupRemoteList(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var d backupRemote
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10)).Decode(&d); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json")
		return
	}
	list, err := listRemoteSnapshots(d)
	if err != nil {
		writeErr(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"snapshots": list})
}

// BackupReceiveRequest brings a destination's snapshot back as a local one.
type BackupReceiveRequest struct {
	backupRemote
	Job   string `json:"job"`
	Share string `json:"share"` // its folder on the destination
	Name  string `json:"name"`  // the snapshot
	Into  string `json:"into"`  // the share's subvolume; received into its .snapshots
}

func (r BackupReceiveRequest) validate() string {
	switch {
	case !reBackupJob.MatchString(r.Job):
		return "invalid job id"
	case !reShareDir.MatchString(r.Share) || r.Share == "." || r.Share == "..":
		return "invalid share folder"
	case !reBackupSnap.MatchString(r.Name):
		return "invalid snapshot name"
	}
	if err := snapshotTarget(r.Into, "btrfs"); err != nil {
		return err.Error()
	}
	if _, err := os.Lstat(filepath.Join(r.Into, ".snapshots", r.Name)); err == nil {
		return "this snapshot is already here"
	}
	return r.backupRemote.validate()
}

// receiveCommand is the systemd-run command line: the destination's
// btrfs send into the share's .snapshots. Values are positional parameters.
func receiveCommand(req BackupReceiveRequest) []string {
	unit := "nos-backup-" + req.Job
	head := []string{"systemd-run", "--unit=" + unit, "--description=nOS restore " + req.Job, "--no-block",
		"--remain-after-exit", "--property=Type=oneshot", "--", "/bin/bash", "-o", "pipefail", "-c"}
	src := filepath.Join(req.Path, req.Share, req.Name)
	into := filepath.Join(req.Into, ".snapshots")
	if req.Target == "local" {
		return append(head, `mkdir -p "$2" && btrfs send "$1" | btrfs receive "$2"`, "nos-restore", src, into)
	}
	ssh := strings.Join(append([]string{"ssh"}, quoteAll(req.sshArgs()[:len(req.sshArgs())-2])...), " ")
	return append(head,
		`mkdir -p "$2" && `+ssh+` -- "$3" "btrfs send $1" | btrfs receive "$2"`,
		"nos-restore", src, into, req.User+"@"+req.Host)
}

func handleBackupReceive(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var req BackupReceiveRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10)).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json")
		return
	}
	if msg := req.validate(); msg != "" {
		writeErr(w, http.StatusBadRequest, msg)
		return
	}
	cmd := receiveCommand(req)
	if out, err := runCombined(slowTimeout, cmd[0], cmd[1:]...); err != nil {
		writeErr(w, http.StatusInternalServerError, "systemd-run: "+strings.TrimSpace(string(out)))
		return
	}
	logAuthPriv(fmt.Sprintf("backup.receive job=%s from=%s/%s/%s into=%s", req.Job, req.Path, req.Share, req.Name, req.Into))
	writeJSON(w, http.StatusAccepted, map[string]any{"ok": true, "unit": "nos-backup-" + req.Job})
}
