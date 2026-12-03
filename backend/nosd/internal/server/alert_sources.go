package server

import (
	"fmt"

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
