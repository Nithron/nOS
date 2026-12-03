/**
 * NithronSync API Client
 * Handles sync device management and file synchronization operations
 */

import { formatDate } from '@/lib/datetime'

import http from '@/lib/nos-client';

// ============================================================================
// Types
// ============================================================================

export type DeviceType = 'windows' | 'linux' | 'macos' | 'android' | 'ios';

export interface SyncDevice {
  id: string;
  device_name: string;
  device_type: DeviceType;
  os_version?: string;
  client_version?: string;
  created_at: string;
  last_sync_at?: string;
  last_seen_at?: string;
  last_ip?: string;
  sync_count: number;
  bytes_synced: number;
  is_revoked: boolean;
}

export interface DeviceRegisterRequest {
  device_name: string;
  device_type: DeviceType;
  os_version?: string;
  client_version?: string;
}

export interface DeviceRegisterResponse {
  device_id: string;
  device_token: string;
  refresh_token: string;
  expires_at: string;
  /** SHA-256 of the web certificate's public key, for the client to pin */
  server_key_sha256?: string;
}

export interface SyncShare {
  share_id: string;
  share_name: string;
  share_path: string;
  sync_enabled: boolean;
  total_size: number;
  file_count: number;
  max_sync_size?: number;
  exclude_patterns?: string[];
}

// Conflict types
export type ConflictResolution = 'keep_local' | 'keep_remote' | 'keep_both';

export interface FileVersion {
  hash: string;
  size: number;
  modified: string;
  modified_by?: string;
}

export interface SyncConflict {
  id: string;
  share_id: string;
  device_id: string;
  path: string;
  /** The device's version, beside the file (nOS's version keeps path). */
  copy_path: string;
  local_version: FileVersion;
  remote_version: FileVersion;
  detected_at: string;
  resolved: boolean;
  resolution?: ConflictResolution;
  resolved_at?: string;
  resolved_by?: string;
}

// Activity types
export type ActivityAction = 'upload' | 'download' | 'delete' | 'rename' | 'conflict';
export type ActivityStatus = 'pending' | 'in_progress' | 'completed' | 'failed';

export interface SyncActivity {
  id: string;
  device_id: string;
  share_id: string;
  action: ActivityAction;
  path: string;
  old_path?: string;
  size?: number;
  status: ActivityStatus;
  error?: string;
  started_at: string;
  completed_at?: string;
  progress?: number;
}

export interface ActivityListResponse {
  activities: SyncActivity[];
  total: number;
  page: number;
  page_size: number;
}

export interface ActivityStats {
  total: number;
  uploads: number;
  downloads: number;
  deletes: number;
  conflicts: number;
  completed: number;
  failed: number;
  bytes_synced: number;
}

// Collaboration types
export type SharePermission = 'read' | 'write' | 'admin';
export type InviteStatus = 'pending' | 'accepted' | 'declined' | 'expired';

export interface FolderMember {
  user_id: string;
  username: string;
  permission: SharePermission;
  added_at: string;
  added_by: string;
}

export interface SharedFolder {
  id: string;
  share_id: string;
  path: string;
  name: string;
  owner_id: string;
  owner_name: string;
  created_at: string;
  members: FolderMember[];
}

export interface ShareInvite {
  id: string;
  shared_folder_id: string;
  folder_name: string;
  inviter_id: string;
  inviter_name: string;
  invitee_id: string;
  invitee_email?: string;
  permission: SharePermission;
  status: InviteStatus;
  message?: string;
  created_at: string;
  expires_at: string;
  responded_at?: string;
}

// ============================================================================
// API Functions
// ============================================================================

const BASE_PATH = '/v1/sync';

/**
 * Register a new sync device
 * Note: This requires user session authentication, not device token
 */
export async function registerDevice(request: DeviceRegisterRequest): Promise<DeviceRegisterResponse> {
  return http.post<DeviceRegisterResponse>(`${BASE_PATH}/devices/register`, request);
}

/**
 * List all sync devices for the current user
 */
export async function listDevices(): Promise<{ devices: SyncDevice[]; count: number }> {
  return http.get<{ devices: SyncDevice[]; count: number }>(`${BASE_PATH}/devices`);
}

/**
 * Revoke a device's access
 */
export async function revokeDevice(deviceId: string): Promise<void> {
  return http.del<void>(`${BASE_PATH}/devices/${deviceId}`);
}

/**
 * Update a device (e.g., rename)
 */
export async function updateDevice(deviceId: string, updates: { device_name?: string }): Promise<SyncDevice> {
  return http.patch<SyncDevice>(`${BASE_PATH}/devices/${deviceId}`, updates);
}

/**
 * List sync-enabled shares accessible to the current user/device
 */
export async function listSyncShares(): Promise<{ shares: SyncShare[]; count: number }> {
  return http.get<{ shares: SyncShare[]; count: number }>(`${BASE_PATH}/shares`);
}

/**
}

// ============================================================================
// Conflict API Functions
// ============================================================================

/**
 * List sync conflicts
 */
export async function listConflicts(shareId?: string, unresolvedOnly = true): Promise<SyncConflict[]> {
  const params: Record<string, string> = {};
  if (shareId) params.share_id = shareId;
  if (unresolvedOnly) params.unresolved_only = 'true';
  return http.get<SyncConflict[]>(`${BASE_PATH}/conflicts`, params);
}

/**
 * Resolve a conflict
 */
export async function resolveConflict(
  conflictId: string,
  resolution: ConflictResolution
): Promise<SyncConflict> {
  return http.put<SyncConflict>(`${BASE_PATH}/conflicts/${conflictId}`, { resolution });
}

// ============================================================================
// Activity API Functions
// ============================================================================

/**
 * List sync activity with pagination
 */
export async function listActivity(
  shareId?: string,
  page = 1,
  pageSize = 50
): Promise<ActivityListResponse> {
  const params: Record<string, string> = {
    page: page.toString(),
    page_size: pageSize.toString(),
  };
  if (shareId) params.share_id = shareId;
  return http.get<ActivityListResponse>(`${BASE_PATH}/activity`, params);
}

/**
 * Get activity statistics
 */
export async function getActivityStats(shareId?: string): Promise<ActivityStats> {
  const params: Record<string, string> = {};
  if (shareId) params.share_id = shareId;
  return http.get<ActivityStats>(`${BASE_PATH}/activity/stats`, params);
}

// ============================================================================
// Collaboration API Functions
// ============================================================================

/**
 * List shared folders accessible to the user
 */
export async function listSharedFolders(): Promise<{ folders: SharedFolder[]; count: number }> {
  return http.get<{ folders: SharedFolder[]; count: number }>(`${BASE_PATH}/shared-folders`);
}

/**
 * Create a new shared folder
 */
export async function createSharedFolder(
  shareId: string,
  path: string,
  name: string,
  ownerName: string
): Promise<SharedFolder> {
  return http.post<SharedFolder>(`${BASE_PATH}/shared-folders`, {
    share_id: shareId,
    path,
    name,
    owner_name: ownerName,
  });
}

/**
 * Delete a shared folder
 */
export async function deleteSharedFolder(folderId: string): Promise<void> {
  return http.del<void>(`${BASE_PATH}/shared-folders/${folderId}`);
}

/**
 * Remove a member from a shared folder
 */
export async function removeFolderMember(folderId: string, userId: string): Promise<void> {
  return http.del<void>(`${BASE_PATH}/shared-folders/${folderId}/members/${userId}`);
}

/**
 * List pending invitations
 */
export async function listPendingInvites(): Promise<{ invites: ShareInvite[]; count: number }> {
  return http.get<{ invites: ShareInvite[]; count: number }>(`${BASE_PATH}/invites`);
}

/**
 * Accept an invitation
 */
export async function acceptInvite(inviteId: string, username: string): Promise<ShareInvite> {
  return http.put<ShareInvite>(`${BASE_PATH}/invites/${inviteId}/accept`, { username });
}

/**
 * Decline an invitation
 */
export async function declineInvite(inviteId: string): Promise<ShareInvite> {
  return http.put<ShareInvite>(`${BASE_PATH}/invites/${inviteId}/decline`, {});
}

// ============================================================================
// Utility Functions
// ============================================================================

/**
 * Format device type for display
 */
export function formatDeviceType(type: DeviceType): string {
  const labels: Record<DeviceType, string> = {
    windows: 'Windows',
    linux: 'Linux',
    macos: 'macOS',
    android: 'Android',
    ios: 'iOS',
  };
  return labels[type] || type;
}

/**
 * Format relative time
 */
export function formatRelativeTime(dateString: string | undefined): string {
  if (!dateString) return 'Never';
  
  const date = new Date(dateString);
  const now = new Date();
  const diffMs = now.getTime() - date.getTime();
  const diffSec = Math.floor(diffMs / 1000);
  const diffMin = Math.floor(diffSec / 60);
  const diffHour = Math.floor(diffMin / 60);
  const diffDay = Math.floor(diffHour / 24);
  
  if (diffSec < 60) return 'Just now';
  if (diffMin < 60) return `${diffMin}m ago`;
  if (diffHour < 24) return `${diffHour}h ago`;
  if (diffDay < 7) return `${diffDay}d ago`;
  
  return formatDate(date);
}

/**
 * Check if a device is considered active (seen in last 24 hours)
 */
export function isDeviceActive(device: SyncDevice): boolean {
  if (!device.last_seen_at) return false;
  const lastSeen = new Date(device.last_seen_at);
  const now = new Date();
  const diffMs = now.getTime() - lastSeen.getTime();
  const diffHours = diffMs / (1000 * 60 * 60);
  return diffHours < 24;
}

// ============================================================================
// React Query Keys (for cache management)
// ============================================================================

export const syncKeys = {
  all: ['sync'] as const,
  devices: () => [...syncKeys.all, 'devices'] as const,
  device: (id: string) => [...syncKeys.devices(), id] as const,
  shares: () => [...syncKeys.all, 'shares'] as const,
  changes: (shareId: string) => [...syncKeys.all, 'changes', shareId] as const,
  state: (shareId: string) => [...syncKeys.all, 'state', shareId] as const,
  conflicts: () => [...syncKeys.all, 'conflicts'] as const,
  conflict: (id: string) => [...syncKeys.conflicts(), id] as const,
  activity: () => [...syncKeys.all, 'activity'] as const,
  activityRecent: () => [...syncKeys.activity(), 'recent'] as const,
  activityStats: () => [...syncKeys.activity(), 'stats'] as const,
  sharedFolders: () => [...syncKeys.all, 'shared-folders'] as const,
  sharedFolder: (id: string) => [...syncKeys.sharedFolders(), id] as const,
  invites: () => [...syncKeys.all, 'invites'] as const,
};

// One copy of each, in lib/format (pre-v1 issue 112).
export { formatBytes } from '@/lib/format'
