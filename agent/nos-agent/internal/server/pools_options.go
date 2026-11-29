package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
)

// Pool mount options as one operation: nosd sends the pool's mount point and
// the options; the agent checks both, rewrites that pool's own /etc/fstab
// line (found by its mount point, everything else on it kept; nosuid, nodev
// and nofail always there) and remounts the pool with them. nosd used to send a remount through
// /v1/run, which refused it, and then replaced the pool's fstab line with a
// literal "UUID=<uuid>" line: the next boot couldn't mount the pool.

type poolOptionsRequest struct {
	Mountpoint   string `json:"mountpoint"`
	MountOptions string `json:"mount_options"`
}

type poolOptionsResponse struct {
	OK bool `json:"ok"`
	// Fstab is the pool's line as it is now.
	Fstab string `json:"fstab"`
	// Remounted is false when the pool isn't mounted or the remount failed;
	// the options then apply at the next mount.
	Remounted   bool   `json:"remounted"`
	RemountNote string `json:"remount_note,omitempty"`
}

// validPoolOptions accepts the options the Pool page offers, and nothing that
// changes what the pool's files may do (no suid, dev, exec, subvol...).
func validPoolOptions(s string) ([]string, error) {
	if !mountOptionsRe.MatchString(s) {
		return nil, errors.New("mount options: letters, digits and , = : _ . + - only")
	}
	var out []string
	for _, tok := range strings.Split(s, ",") {
		switch tok = strings.TrimSpace(strings.ToLower(tok)); {
		case tok == "", tok == "nofail", tok == "nosuid", tok == "nodev":
			continue // always added: poolAlwaysOptions and nofail
		case tok == "noatime", tok == "nodiratime", tok == "relatime", tok == "ssd", tok == "nossd",
			tok == "autodefrag", tok == "noautodefrag", tok == "discard", tok == "discard=async", tok == "nodiscard":
		case strings.HasPrefix(tok, "compress=") || strings.HasPrefix(tok, "compress-force="):
			_, val, _ := strings.Cut(tok, "=")
			algo, level, hasLevel := strings.Cut(val, ":")
			if algo != "zstd" {
				return nil, fmt.Errorf("mount option %q: compression is zstd or zstd:<1-15>", tok)
			}
			if hasLevel {
				if n, err := strconv.Atoi(level); err != nil || n < 1 || n > 15 {
					return nil, fmt.Errorf("mount option %q: zstd level 1 to 15", tok)
				}
			}
		default:
			return nil, fmt.Errorf("mount option %q is not allowed", tok)
		}
		out = append(out, tok)
	}
	if len(out) == 0 {
		return nil, errors.New("mount options: none given")
	}
	return out, nil
}

func handlePoolOptions(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var req poolOptionsRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json")
		return
	}
	if !validPoolMountpoint(req.Mountpoint) {
		writeErr(w, http.StatusBadRequest, "mountpoint: a path below /srv or /mnt")
		return
	}
	opts, err := validPoolOptions(req.MountOptions)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}

	poolOpMu.Lock()
	defer poolOpMu.Unlock()

	var line string
	err = editTab("fstab", func(lines []string) []string {
		for i, ln := range lines {
			f := strings.Fields(ln)
			if len(f) < 4 || strings.HasPrefix(f[0], "#") || f[1] != req.Mountpoint {
				continue
			}
			if f[2] != "btrfs" {
				return lines
			}
			f[3] = strings.Join(append(append(append([]string{}, opts...), poolAlwaysOptions...), "nofail"), ",")
			if len(f) == 4 {
				f = append(f, "0", "0")
			}
			line = strings.Join(f, " ")
			lines[i] = line
			return lines
		}
		return lines
	})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "rewrite /etc/fstab: "+err.Error())
		return
	}
	if line == "" {
		writeErr(w, http.StatusNotFound, "/etc/fstab has no btrfs line for "+req.Mountpoint)
		return
	}

	resp := poolOptionsResponse{OK: true, Fstab: line}
	mounted, err := isMountedBtrfs(req.Mountpoint)
	switch {
	case err != nil:
		resp.RemountNote = "could not read the mounts: " + err.Error()
	case !mounted:
		resp.RemountNote = "the pool isn't mounted; the options apply when it is"
	default:
		ctx, cancel := context.WithTimeout(r.Context(), poolOpTimeout)
		defer cancel()
		remount := append(append([]string{}, opts...), poolAlwaysOptions...)
		if out, err := poolCommand(ctx, "mount", "-o", "remount,"+strings.Join(remount, ","), req.Mountpoint); err != nil {
			resp.RemountNote = "remount failed, the options apply at the next mount: " + truncate(out, 400)
		} else {
			resp.Remounted = true
		}
	}
	writeJSON(w, http.StatusOK, resp)
}

func isMountedBtrfs(mountpoint string) (bool, error) {
	mounts, err := readMounts()
	if err != nil {
		return false, err
	}
	for _, m := range mounts {
		if m.target == mountpoint && m.fstype == "btrfs" {
			return true, nil
		}
	}
	return false, nil
}
