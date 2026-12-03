package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"path/filepath"
	"strings"
)

// Sending a snapshot to an rclone destination, and bringing one back
// through its chain of streams (F-10 part c). Both run as transient units,
// followed with /v1/backup/status like an SSH send.

type rcloneSendRequest struct {
	Job      string `json:"job"`
	Remote   string `json:"remote"`
	Snapshot string `json:"snapshot"`
	Parent   string `json:"parent,omitempty"`
	Share    string `json:"share"`
}

func (r rcloneSendRequest) file() string {
	name := filepath.Base(r.Snapshot)
	if r.Parent != "" {
		return fmt.Sprintf("%s.from-%s.btrfs", name, filepath.Base(r.Parent))
	}
	return name + ".full.btrfs"
}

func (r rcloneSendRequest) validate() string {
	switch {
	case !reBackupJob.MatchString(r.Job):
		return "invalid job id"
	case !reRemoteName.MatchString(r.Remote):
		return "invalid remote name"
	case !reSnapPath.MatchString(r.Snapshot) || strings.Contains(r.Snapshot, ".."):
		return "snapshot must be a snapshot made by nOS"
	case r.Parent != "" && (!reSnapPath.MatchString(r.Parent) || filepath.Dir(r.Parent) != filepath.Dir(r.Snapshot)):
		return "parent must be an earlier snapshot of the same folder"
	case !reShareDir.MatchString(r.Share):
		return "invalid share folder"
	}
	return ""
}

func unitHead(job, what string) []string {
	return []string{"systemd-run", "--unit=nos-backup-" + job, "--description=nOS " + what + " " + job, "--no-block",
		"--remain-after-exit", "--property=Type=oneshot", "--", "/bin/bash", "-o", "pipefail", "-c"}
}

// rcloneSendCommand: btrfs send into rclone rcat; values are $1...
func rcloneSendCommand(req rcloneSendRequest) []string {
	script := `p=(); [ -n "$2" ] && p=(-p "$2"); btrfs send "${p[@]}" "$1" | rclone --config "$3" rcat "$4"`
	return append(unitHead(req.Job, "backup"), script, "nos-backup", req.Snapshot, req.Parent, rcloneConf,
		req.Remote+":"+req.Share+"/"+req.file())
}

type rcloneReceiveRequest struct {
	Job    string   `json:"job"`
	Remote string   `json:"remote"`
	Share  string   `json:"share"`
	Files  []string `json:"files"` // a full stream, then increments, in order
	Into   string   `json:"into"`  // the share's subvolume
}

func (r rcloneReceiveRequest) validate() string {
	switch {
	case !reBackupJob.MatchString(r.Job):
		return "invalid job id"
	case !reRemoteName.MatchString(r.Remote):
		return "invalid remote name"
	case !reShareDir.MatchString(r.Share):
		return "invalid share folder"
	case len(r.Files) == 0 || len(r.Files) > 64:
		return "between 1 and 64 streams"
	}
	for i, f := range r.Files {
		m := reStreamFile.FindStringSubmatch(f)
		if m == nil {
			return "invalid stream name"
		}
		if (i == 0) != (m[2] == "full") {
			return "the first stream must be whole, the others increments"
		}
		if i > 0 && m[3] != reStreamFile.FindStringSubmatch(r.Files[i-1])[1] {
			return "each increment must follow the stream before it"
		}
	}
	if err := snapshotTarget(r.Into, "btrfs"); err != nil {
		return err.Error()
	}
	return ""
}

// rcloneReceiveCommand receives each stream in order into a folder of its
// own in the share's .snapshots, deleting each one received only on the way
// once the next is in, then moves the target into .snapshots. Snapshots of
// the chain that are still here are left alone, and the folder goes again
// whatever happens. $1 config, $2 remote:share/, $3 .snapshots, $4 the
// job's folder, $5... the files.
func rcloneReceiveCommand(req rcloneReceiveRequest) []string {
	script := `set -e; cfg="$1"; src="$2"; into="$3"; tmp="$4"; shift 4
last=""; for f in "$@"; do last="${f%%.*}"; done
mkdir -p "$into"
if [ -e "$into/$last" ]; then echo "$last is already here" >&2; exit 1; fi
mkdir "$tmp"
clean() { for s in "$tmp"/*; do [ -e "$s" ] && btrfs subvolume delete "$s" >/dev/null; done; rmdir "$tmp"; }
trap clean EXIT
prev=""; for f in "$@"; do rclone --config "$cfg" cat "$src$f" | btrfs receive "$tmp"
  if [ -n "$prev" ]; then btrfs subvolume delete "$tmp/$prev" >/dev/null; fi; prev="${f%%.*}"; done
mv "$tmp/$last" "$into/$last"`
	snaps := filepath.Join(req.Into, ".snapshots")
	args := append(unitHead(req.Job, "restore"), script, "nos-restore", rcloneConf, req.Remote+":"+req.Share+"/",
		snaps, filepath.Join(snaps, ".receiving-"+req.Job))
	return append(args, req.Files...)
}

func handleRcloneSend(w http.ResponseWriter, r *http.Request) {
	var req rcloneSendRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10)).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json")
		return
	}
	if msg := req.validate(); msg != "" {
		writeErr(w, http.StatusBadRequest, msg)
		return
	}
	cmd := rcloneSendCommand(req)
	if out, err := runCombined(slowTimeout, cmd[0], cmd[1:]...); err != nil {
		writeErr(w, http.StatusInternalServerError, "systemd-run: "+strings.TrimSpace(string(out)))
		return
	}
	logAuthPriv("backup.rclone.send job=" + req.Job + " snapshot=" + req.Snapshot + " remote=" + req.Remote)
	writeJSON(w, http.StatusAccepted, map[string]any{"ok": true, "file": req.file()})
}

func handleRcloneReceive(w http.ResponseWriter, r *http.Request) {
	var req rcloneReceiveRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json")
		return
	}
	if msg := req.validate(); msg != "" {
		writeErr(w, http.StatusBadRequest, msg)
		return
	}
	cmd := rcloneReceiveCommand(req)
	if out, err := runCombined(slowTimeout, cmd[0], cmd[1:]...); err != nil {
		writeErr(w, http.StatusInternalServerError, "systemd-run: "+strings.TrimSpace(string(out)))
		return
	}
	logAuthPriv(fmt.Sprintf("backup.rclone.receive job=%s remote=%s share=%s streams=%d", req.Job, req.Remote, req.Share, len(req.Files)))
	writeJSON(w, http.StatusAccepted, map[string]any{"ok": true})
}
