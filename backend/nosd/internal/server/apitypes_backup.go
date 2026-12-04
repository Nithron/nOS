package server

import (
	"net/http"

	"nos/backend/nosd/pkg/backup"
)

// The backup area's bodies (F-15): schedules, local snapshots, targets,
// destinations, replication, restore and jobs, all under /api/v1/backup.
func init() {
	describe("GET", "/api/v1/backup/schedules", opTypes{Out: backupScheduleList{}})
	describe("POST", "/api/v1/backup/schedules", opTypes{In: backup.Schedule{}, Out: backup.Schedule{}, Status: http.StatusCreated})
	describe("GET", "/api/v1/backup/schedules/{id}", opTypes{Out: backup.Schedule{}})
	// The body is merged over the schedule as it is: any subset of its fields.
	describe("PATCH", "/api/v1/backup/schedules/{id}", opTypes{In: backup.Schedule{}, Out: backup.Schedule{}})
	describe("DELETE", "/api/v1/backup/schedules/{id}", opTypes{Out: backupStatusReply{}})

	describe("GET", "/api/v1/backup/targets", opTypes{Out: []SnapshotTarget{}})

	describe("GET", "/api/v1/backup/snapshots", opTypes{Out: backupSnapshotList{}})
	describe("POST", "/api/v1/backup/snapshots/create", opTypes{In: snapshotCreateRequest{}, Out: backup.BackupJob{}, Status: http.StatusAccepted})
	describe("DELETE", "/api/v1/backup/snapshots/{id}", opTypes{Out: backupStatusReply{}})
	describe("GET", "/api/v1/backup/snapshots/{id}/files", opTypes{Out: snapshotFilesAnswer{}})
	describe("POST", "/api/v1/backup/snapshots/{id}/restore", opTypes{In: snapshotRestoreRequest{}, Out: snapshotRestoreResult{}})
	describe("GET", "/api/v1/backup/snapshots/stats", opTypes{Out: backup.SnapshotStats{}})

	describe("GET", "/api/v1/backup/destinations", opTypes{Out: backupDestinationList{}})
	describe("POST", "/api/v1/backup/destinations", opTypes{In: backup.Destination{}, Out: backup.Destination{}, Status: http.StatusCreated})
	describe("GET", "/api/v1/backup/destinations/{id}", opTypes{Out: backup.Destination{}})
	describe("PATCH", "/api/v1/backup/destinations/{id}", opTypes{In: backup.Destination{}, Out: backup.Destination{}})
	describe("DELETE", "/api/v1/backup/destinations/{id}", opTypes{Out: backupStatusReply{}})
	describe("POST", "/api/v1/backup/destinations/{id}/test", opTypes{Out: destinationTestResult{}})
	describe("POST", "/api/v1/backup/destinations/{id}/key", opTypes{In: destinationKeyRequest{}, Out: backupStatusReply{}})
	describe("GET", "/api/v1/backup/destinations/{id}/snapshots", opTypes{Out: destinationSnapshotList{}})

	describe("POST", "/api/v1/backup/replicate", opTypes{In: replicateRequest{}, Out: backup.BackupJob{}, Status: http.StatusAccepted})

	describe("POST", "/api/v1/backup/restore/plan", opTypes{In: restoreRequest{}, Out: backup.RestorePlan{}})
	describe("POST", "/api/v1/backup/restore/apply", opTypes{In: restoreRequest{}, Out: backup.BackupJob{}, Status: http.StatusAccepted})
	describe("GET", "/api/v1/backup/restore/points", opTypes{Out: restorePointList{}})
	describe("POST", "/api/v1/backup/restore/fetch", opTypes{In: restoreFetchRequest{}, Out: backup.BackupJob{}, Status: http.StatusAccepted})

	describe("GET", "/api/v1/backup/jobs", opTypes{Out: backupJobList{}})
	describe("GET", "/api/v1/backup/jobs/{id}", opTypes{Out: backup.BackupJob{}})
	describe("POST", "/api/v1/backup/jobs/{id}/cancel", opTypes{Out: backupStatusReply{}})
}
