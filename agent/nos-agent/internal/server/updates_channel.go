package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
)

// nosAptSource is the APT source for nOS's own repository
// (https://nos.nithron.com/apt), written by the installer. Its Suites line is
// the update channel. A variable so tests can point it elsewhere.
var nosAptSource = "/etc/apt/sources.list.d/nos.sources"

var suitesLine = regexp.MustCompile(`(?m)^Suites:[ \t]*\S+[ \t]*$`)

type UpdatesChannelRequest struct {
	Channel string `json:"channel"`
}

type UpdatesChannelResponse struct {
	// Source is false when the system has no nOS APT source (installed
	// another way); the channel then changes nothing.
	Source bool `json:"source"`
}

// handleUpdatesChannel points the nOS APT source at the channel's suite
// (stable or beta).
func handleUpdatesChannel(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var req UpdatesChannelRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid request")
		return
	}
	if req.Channel != "stable" && req.Channel != "beta" {
		writeErr(w, http.StatusBadRequest, "channel must be stable or beta")
		return
	}
	found, err := setAptSuite(nosAptSource, req.Channel)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, UpdatesChannelResponse{Source: found})
}

// setAptSuite rewrites the Suites line of a deb822 source file. It reports
// false, and changes nothing, when the file doesn't exist.
func setAptSuite(path, suite string) (bool, error) {
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("read %s: %w", path, err)
	}
	if !suitesLine.Match(b) {
		return false, fmt.Errorf("%s has no Suites line", path)
	}
	out := suitesLine.ReplaceAll(b, []byte("Suites: "+suite))
	tmp, err := os.CreateTemp(filepath.Dir(path), ".nos.sources-*")
	if err != nil {
		return false, err
	}
	defer os.Remove(tmp.Name()) // no-op once renamed
	if _, err := tmp.Write(out); err != nil {
		tmp.Close()
		return false, err
	}
	if err := tmp.Chmod(0o644); err != nil {
		tmp.Close()
		return false, err
	}
	if err := tmp.Close(); err != nil {
		return false, err
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		return false, err
	}
	return true, nil
}
