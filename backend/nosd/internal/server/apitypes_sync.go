package server

import (
	"net/http"

	nosync "nos/backend/nosd/pkg/sync"
)

// NithronSync: devices, shares, files, state, conflicts, activity and
// shared folders (F-15).
func init() {
	// Devices.
	describe("POST", "/api/v1/sync/devices/register", opTypes{In: nosync.DeviceRegisterRequest{}, Out: nosync.DeviceRegisterResponse{}, Status: http.StatusCreated})
	describe("POST", "/api/v1/sync/devices/refresh", opTypes{In: nosync.DeviceRefreshRequest{}, Out: nosync.DeviceRefreshResponse{}})
	describe("GET", "/api/v1/sync/devices", opTypes{Out: syncDeviceList{}})
	describe("GET", "/api/v1/sync/devices/{device_id}", opTypes{Out: nosync.DeviceTokenPublic{}})
	describe("PATCH", "/api/v1/sync/devices/{device_id}", opTypes{In: deviceRenameRequest{}, Out: nosync.DeviceTokenPublic{}})
	describe("DELETE", "/api/v1/sync/devices/{device_id}", opTypes{})

	// Shares, configuration and changes.
	describe("GET", "/api/v1/sync/shares", opTypes{Out: syncShareList{}})
	describe("GET", "/api/v1/sync/config", opTypes{Out: nosync.SyncConfig{}})
	describe("GET", "/api/v1/sync/changes", opTypes{Out: nosync.ChangesResponse{}})

	// Files.
	describe("GET", "/api/v1/sync/files/{share_id}/metadata", opTypes{Out: nosync.FileMetadata{}})
	describe("POST", "/api/v1/sync/files/{share_id}/metadata", opTypes{In: fileMetadataRequest{}, Out: fileMetadataList{}})
	describe("POST", "/api/v1/sync/files/{share_id}/hash", opTypes{In: nosync.BlockHashRequest{}, Out: nosync.BlockHashResponse{}})
	describe("POST", "/api/v1/sync/files/{share_id}/delta", opTypes{In: DeltaUploadRequest{}, Out: deltaUploadResult{}})

	// A device's sync state of a share.
	describe("GET", "/api/v1/sync/state/{share_id}", opTypes{Out: nosync.SyncState{}})
	describe("PUT", "/api/v1/sync/state/{share_id}", opTypes{In: nosync.SyncState{}, Out: nosync.SyncState{}})

	// Conflicts.
	describe("GET", "/api/v1/sync/conflicts", opTypes{Out: []*nosync.SyncConflict{}})
	describe("POST", "/api/v1/sync/conflicts", opTypes{In: conflictReportRequest{}, Out: nosync.SyncConflict{}, Status: http.StatusCreated})
	describe("GET", "/api/v1/sync/conflicts/{conflict_id}", opTypes{Out: nosync.SyncConflict{}})
	describe("PUT", "/api/v1/sync/conflicts/{conflict_id}", opTypes{In: conflictResolveRequest{}, Out: nosync.SyncConflict{}})

	// Activity.
	describe("GET", "/api/v1/sync/activity", opTypes{Out: nosync.ActivityListResponse{}})
	describe("GET", "/api/v1/sync/activity/recent", opTypes{Out: []*nosync.SyncActivity{}})
	describe("GET", "/api/v1/sync/activity/stats", opTypes{Out: map[string]int64{}})

	// Shared folders.
	describe("GET", "/api/v1/sync/shared-folders", opTypes{Out: sharedFolderList{}})
	describe("POST", "/api/v1/sync/shared-folders", opTypes{In: sharedFolderRequest{}, Out: nosync.SharedFolder{}, Status: http.StatusCreated})
	describe("GET", "/api/v1/sync/shared-folders/{folder_id}", opTypes{Out: nosync.SharedFolder{}})
	describe("DELETE", "/api/v1/sync/shared-folders/{folder_id}", opTypes{})
	describe("POST", "/api/v1/sync/shared-folders/{folder_id}/members", opTypes{In: folderMemberRequest{}, Out: nosync.SharedFolder{}})
	describe("PUT", "/api/v1/sync/shared-folders/{folder_id}/members/{user_id}", opTypes{In: folderPermissionRequest{}, Out: nosync.SharedFolder{}})
	describe("DELETE", "/api/v1/sync/shared-folders/{folder_id}/members/{user_id}", opTypes{})

	// Invitations.
	describe("GET", "/api/v1/sync/invites", opTypes{Out: inviteList{}})
	describe("POST", "/api/v1/sync/invites", opTypes{In: inviteRequest{}, Out: nosync.ShareInvite{}, Status: http.StatusCreated})
	describe("PUT", "/api/v1/sync/invites/{invite_id}/accept", opTypes{In: inviteAcceptRequest{}, Out: nosync.ShareInvite{}})
	describe("PUT", "/api/v1/sync/invites/{invite_id}/decline", opTypes{Out: nosync.ShareInvite{}})
}
