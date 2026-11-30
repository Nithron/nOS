package server

import (
	"bufio"
	"encoding/json"
	"net/http"
	"os/exec"
)

// followLogsCommand starts `docker compose logs --follow`; tests replace it.
var followLogsCommand = func(r *http.Request, args []string) *exec.Cmd {
	return exec.CommandContext(r.Context(), "docker", args...)
}

// handleAppLogsFollow streams an installed app's container logs, line by
// line, until nosd closes the request (it relays them to the Apps page). nosd
// read them with docker itself, as a member of the docker group, which is
// root by another name.
func handleAppLogsFollow(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var req AppOpRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json")
		return
	}
	if !reAppID.MatchString(req.AppID) {
		writeErr(w, http.StatusBadRequest, "invalid app id")
		return
	}
	args, err := logsArgs(req, true)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeErr(w, http.StatusInternalServerError, "streaming not supported")
		return
	}
	cmd := followLogsCommand(r, args)
	out, err := cmd.StdoutPipe()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	cmd.Stderr = cmd.Stdout
	if err := cmd.Start(); err != nil {
		writeErr(w, http.StatusInternalServerError, "logs: "+err.Error())
		return
	}
	defer func() { _ = cmd.Wait() }()
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	flusher.Flush()
	sc := bufio.NewScanner(out)
	sc.Buffer(make([]byte, 64<<10), 1<<20)
	for sc.Scan() {
		if _, err := w.Write(append(sc.Bytes(), '\n')); err != nil {
			return // nosd went away; the request's context ends the command
		}
		flusher.Flush()
	}
}
