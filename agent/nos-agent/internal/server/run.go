package server

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

type RunStep struct {
	Cmd  string   `json:"cmd"`
	Args []string `json:"args"`
}

type RunRequest struct {
	Steps []RunStep `json:"steps"`
}

type RunResult struct {
	Code   int    `json:"code"`
	Stdout string `json:"stdout"`
	Stderr string `json:"stderr"`
}

// test seam for system dirs
var etcDir = "/etc"

func fsyncDir(dir string) error {
	f, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer f.Close()
	return f.Sync()
}

// handleRun executes a small allowlisted set of commands without a shell.
func handleRun(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var req RunRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json")
		return
	}
	if len(req.Steps) == 0 || len(req.Steps) > 32 {
		writeErr(w, http.StatusBadRequest, "invalid steps")
		return
	}
	results := make([]RunResult, 0, len(req.Steps))
	for _, s := range req.Steps {
		if !allowedCommand(s.Cmd, s.Args) {
			writeErr(w, http.StatusBadRequest, "command not allowed")
			return
		}
		// A device going into a pool must not be in use (mounted, swap,
		// held by LVM, RAID or encryption): adding the system disk would
		// destroy it.
		if devs := devicesBeingAdded(s.Args); len(devs) > 0 {
			mounts, err := readMounts()
			if err != nil {
				writeErr(w, http.StatusInternalServerError, "read the mounts: "+err.Error())
				return
			}
			for _, d := range devs {
				resolved, err := resolveDevice(d)
				if err != nil {
					writeErr(w, http.StatusBadRequest, d+": "+err.Error())
					return
				}
				if why := deviceInUse(resolved, mounts); why != "" {
					writeErr(w, http.StatusConflict, why)
					return
				}
			}
		}
		ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
		defer cancel()
		binary := s.Cmd
		if binary == "btrfs" {
			binary = "/usr/bin/btrfs"
		}
		cmd := exec.CommandContext(ctx, binary, s.Args...)
		cmd.Env = []string{"PATH=/usr/sbin:/usr/bin:/bin", "LANG=C", "LC_ALL=C"}
		var stdoutBuf, stderrBuf bytes.Buffer
		cmd.Stdout = &stdoutBuf
		cmd.Stderr = &stderrBuf
		err := cmd.Run()
		res := RunResult{Stdout: stdoutBuf.String(), Stderr: truncate(stderrBuf.String(), 4096)}
		if err != nil {
			if ee, ok := err.(*exec.ExitError); ok {
				res.Code = ee.ExitCode()
			} else {
				res.Code = -1
			}
		}
		results = append(results, res)
		if res.Code != 0 {
			break
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"results": results})
}

// allowedCommand: /v1/run runs only the btrfs commands pool device changes
// need (device add/remove, replace, balance, filesystem show/usage). Every
// path is a clean device below /dev or a clean pool path below /srv or /mnt,
// and every option a plain flag. (It also ran wipefs, mkfs.btrfs, mount,
// umount and cryptsetup on any device and with any mount options; pool
// create, destroy, import and mount options are operations of their own.)
func allowedCommand(name string, args []string) bool {
	if strings.TrimSpace(name) != "btrfs" || !allowedBtrfsPrefix(args) {
		return false
	}
	for _, a := range args {
		switch {
		case strings.HasPrefix(a, "/dev/"):
			if !validDevice(a) {
				return false
			}
		case strings.HasPrefix(a, "/"):
			if !isAllowedMountPath(a) || filepath.Clean(a) != a {
				return false
			}
		case strings.HasPrefix(a, "-"):
			if !runFlagRe.MatchString(a) {
				return false
			}
		default:
			if !runWordRe.MatchString(a) {
				return false
			}
		}
	}
	return true
}

var (
	runFlagRe = regexp.MustCompile(`^-{1,2}[A-Za-z][A-Za-z0-9=,._-]{0,63}$`)
	runWordRe = regexp.MustCompile(`^[A-Za-z0-9._-]{1,64}$`)
)

// devicesBeingAdded are the devices a btrfs command would take into a pool:
// every device of "device add", the target of "replace start".
func devicesBeingAdded(args []string) []string {
	var devs []string
	for _, a := range args {
		if strings.HasPrefix(a, "/dev/") {
			devs = append(devs, a)
		}
	}
	switch {
	case len(args) >= 2 && args[0] == "device" && args[1] == "add":
		return devs
	case len(args) >= 2 && args[0] == "replace" && args[1] == "start" && len(devs) > 0:
		return devs[len(devs)-1:]
	}
	return nil
}

// validDevice: a clean path below /dev (no "..": /dev/../srv/x.img would be
// a file, which mount loop-mounts).
func validDevice(p string) bool {
	return p != "" && strings.HasPrefix(p, "/dev/") && filepath.Clean(p) == p && !strings.ContainsAny(p, " \t\n\r\x00")
}

func isAllowedMountPath(p string) bool {
	if p == "" || !strings.HasPrefix(p, "/") || strings.ContainsAny(p, " \t\n\r\x00") {
		return false
	}
	// ensure trailing slash comparison is safe for exact prefix
	ps := p
	if !strings.HasSuffix(ps, "/") {
		ps += "/"
	}
	return strings.HasPrefix(ps, "/srv/") || strings.HasPrefix(ps, "/mnt/")
}

func allowedBtrfsPrefix(args []string) bool {
	if len(args) < 2 {
		return false
	}
	allowed := [][]string{
		{"device", "add"}, {"device", "remove"},
		{"replace", "start"}, {"replace", "status"},
		{"balance", "start"}, {"balance", "status"}, {"balance", "cancel"},
		{"filesystem", "show"}, {"filesystem", "usage"},
	}
	for _, pref := range allowed {
		if len(args) < len(pref) {
			continue
		}
		ok := true
		for i := range pref {
			if args[i] != pref[i] {
				ok = false
				break
			}
		}
		if ok {
			return true
		}
	}
	return false
}

func truncate(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[:max]
}

// Fstab helpers
