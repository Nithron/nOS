package app

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	gruntime "runtime"
	"time"

	"nos/clients/sync-core/db"
	"nos/clients/sync-core/engine"
)

// ActivityResponse is one row of the activity list, with the names the
// window reads (pre-v1 #79: db.Activity went out with Go's field names, so
// every row showed as failed, without its path).
type ActivityResponse struct {
	ID               int64     `json:"id"`
	ShareID          string    `json:"share_id"`
	Path             string    `json:"path"`
	Action           string    `json:"action"`
	Status           string    `json:"status"`
	Message          string    `json:"message"`
	Reason           string    `json:"reason,omitempty"` // a plain sentence, for a failed row
	BytesTransferred int64     `json:"bytes_transferred"`
	CreatedAt        time.Time `json:"created_at"`
}

func activityResponses(acts []db.Activity) []ActivityResponse {
	out := make([]ActivityResponse, 0, len(acts))
	for _, a := range acts {
		row := ActivityResponse{ID: a.ID, ShareID: a.ShareID, Path: a.Path, Action: a.Action, Status: a.Status,
			Message: a.Message, BytesTransferred: a.BytesTransferred, CreatedAt: a.CreatedAt}
		if a.Status == "error" && a.Message != "" {
			row.Reason = engine.PlainReason(a.Action, a.Message)
		}
		out = append(out, row)
	}
	return out
}

// errNotRunning: the sync engine isn't running (not paired yet).
var errNotRunning = errors.New("the sync isn't running: connect to nOS first")

// GetProblems lists the files that didn't sync and the open conflicts
// (pre-v1 #79).
func (a *App) GetProblems() (engine.Problems, error) {
	eng := a.eng()
	if eng == nil {
		return engine.Problems{Failed: []engine.FailedFile{}, Conflicts: []engine.OpenConflict{}}, nil
	}
	return eng.Problems()
}

// RetryFailed tries a file that didn't sync again, now.
func (a *App) RetryFailed(id int64) error {
	eng := a.eng()
	if eng == nil {
		return errNotRunning
	}
	if err := eng.RetryFailed(id); err != nil {
		return err
	}
	eng.SyncNow()
	return nil
}

// RetryAllFailed tries every file that didn't sync again, now.
func (a *App) RetryAllFailed() error {
	eng := a.eng()
	if eng == nil {
		return errNotRunning
	}
	if err := eng.RetryAllFailed(); err != nil {
		return err
	}
	eng.SyncNow()
	return nil
}

// DismissConflict takes a conflict off the list; its files stay.
func (a *App) DismissConflict(id int64) error {
	eng := a.eng()
	if eng == nil {
		return errNotRunning
	}
	return eng.DismissConflict(id)
}

// ShowInFolder opens the folder that holds a share's file (selecting it on
// macOS).
func (a *App) ShowInFolder(shareID, path string) error {
	eng := a.eng()
	if eng == nil {
		return errNotRunning
	}
	local, err := eng.LocalPath(shareID, path)
	if err != nil {
		return err
	}
	_, statErr := os.Stat(local) // a case clash's file isn't here: its folder is
	name, args := revealCommand(gruntime.GOOS, local, statErr == nil)
	return exec.Command(name, args...).Start()
}

// revealCommand opens the file manager at file's folder, selecting the file
// on macOS when it exists. (Windows' explorer /select can't take a path
// with spaces through Go's quoting, so it opens the folder.)
func revealCommand(goos, file string, exists bool) (string, []string) {
	switch goos {
	case "windows":
		return "explorer", []string{filepath.Dir(file)}
	case "darwin":
		if !exists {
			return "open", []string{filepath.Dir(file)}
		}
		return "open", []string{"-R", file}
	default:
		return "xdg-open", []string{filepath.Dir(file)}
	}
}
