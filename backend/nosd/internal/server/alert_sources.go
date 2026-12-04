package server

import (
	"fmt"
	"sync"
	"time"

	"nos/backend/nosd/pkg/alerts"
	"nos/backend/nosd/pkg/backup"
)

// Where nOS raises alerts (pre-v1 F-11). Each source raises an alert for
// a key and resolves it when the same key is fine again.

// backupAlert is the key and title of a finished job's alert: a schedule's
// snapshots, a destination's copies, or restores.
func backupAlert(h *BackupHandler, job backup.BackupJob) (key, title string) {
	switch {
	case job.Type == "replicate" && job.DestinationID != "":
		name := job.DestinationID
		if d, err := h.replicator.GetDestination(job.DestinationID); err == nil {
			name = d.Name
		}
		return "destination:" + job.DestinationID, fmt.Sprintf("Sending snapshots to %s failed", name)
	case job.Type == "restore":
		return "restore", "A restore failed"
	case job.ScheduleID != "":
		name := job.ScheduleID
		if s, err := h.scheduler.GetSchedule(job.ScheduleID); err == nil {
			name = s.Name
		}
		return "schedule:" + job.ScheduleID, fmt.Sprintf("Backup schedule %s failed", name)
	}
	return "snapshots", "A snapshot failed"
}

// backupAlerts raises backup.failed when a job fails and resolves it on
// the same key's next success.
func backupAlerts(engine *alerts.Engine, h *BackupHandler) func(backup.BackupJob) {
	return func(job backup.BackupJob) {
		key, title := backupAlert(h, job)
		if job.State == backup.JobStateFailed {
			engine.Raise(alerts.KindBackupFailed, key, alerts.SeverityCritical, title, job.Error)
			return
		}
		engine.Resolve(alerts.KindBackupFailed, key, "The next one succeeded.")
	}
}

// updateAlerts raises update.failed when an update fails and resolves it
// when one is installed.
func updateAlerts(engine *alerts.Engine) func(ok bool, msg string) {
	return func(ok bool, msg string) {
		if ok {
			engine.Resolve(alerts.KindUpdateFailed, "system", "An update was installed.")
			return
		}
		engine.Raise(alerts.KindUpdateFailed, "system", alerts.SeverityCritical, "An update failed", msg)
	}
}

// signinWatch counts failed sign-ins per address. Enough within the window
// raise signin.failed for the address; a sweep resolves it once the
// address has been quiet for the window.
type signinWatch struct {
	engine *alerts.Engine
	mu     sync.Mutex
	fails  map[string][]time.Time
	now    func() time.Time
}

func newSigninWatch(engine *alerts.Engine) *signinWatch {
	return &signinWatch{engine: engine, fails: map[string][]time.Time{}, now: time.Now}
}

const maxSigninAddresses = 10000

func (w *signinWatch) failed(ip, username string) {
	set := w.engine.GetSettings()
	window := time.Duration(set.SigninWindow) * time.Minute
	now := w.now()
	w.mu.Lock()
	var recent []time.Time
	for _, t := range w.fails[ip] {
		if now.Sub(t) < window {
			recent = append(recent, t)
		}
	}
	recent = append(recent, now)
	if _, known := w.fails[ip]; known || len(w.fails) < maxSigninAddresses {
		w.fails[ip] = recent
	}
	n := len(recent)
	w.mu.Unlock()
	if n < set.SigninFailures {
		return
	}
	detail := fmt.Sprintf("%d failed sign-ins in %d minutes from %s", n, set.SigninWindow, ip)
	if username != "" {
		detail += ", the last as " + username
	}
	w.engine.Raise(alerts.KindSigninsFailed, ip, alerts.SeverityWarning, "Failed sign-ins from "+ip, detail+".")
}

// sweep forgets old failures and resolves the addresses quiet for the
// window.
func (w *signinWatch) sweep() {
	window := time.Duration(w.engine.GetSettings().SigninWindow) * time.Minute
	now := w.now()
	w.mu.Lock()
	quiet := map[string]bool{}
	for ip, ts := range w.fails {
		if len(ts) == 0 || now.Sub(ts[len(ts)-1]) >= window {
			delete(w.fails, ip)
			quiet[ip] = true
		}
	}
	w.mu.Unlock()
	for _, ip := range w.engine.OpenKeys(alerts.KindSigninsFailed) {
		w.mu.Lock()
		_, still := w.fails[ip]
		w.mu.Unlock()
		if quiet[ip] || !still {
			w.engine.Resolve(alerts.KindSigninsFailed, ip, "No failed sign-ins from there since.")
		}
	}
}
