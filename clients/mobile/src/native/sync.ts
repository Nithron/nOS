/**
 * Offline sync on the phone (android/.../offline): the one stored pairing,
 * pinned files, camera upload and "Sync now". The sync runs in background
 * jobs, with the app open or not; this side only asks and shows. Absent
 * where it isn't built yet (iOS, tests): callers fall back or hide it.
 */

import {NativeModules} from 'react-native';
import type {Credentials} from '../api/credentials';

export type PinState =
  | 'waiting'
  | 'downloading'
  | 'downloaded'
  | 'uploading'
  | 'conflict'
  | 'failed';

export interface PinnedFile {
  shareId: string;
  path: string;
  /** The pinned folder it came from ('' when pinned on its own). */
  folder: string;
  size: number;
  state: PinState;
  /** 0-100 while downloading. */
  progress: number;
  message: string;
}

export interface PinnedFolder {
  shareId: string;
  path: string;
}

export interface Pins {
  files: PinnedFile[];
  folders: PinnedFolder[];
}

export interface CameraUpload {
  enabled: boolean;
  shareId: string;
  folder: string;
  wifiOnly: boolean;
  uploaded: number;
  /** ms since the epoch; 0 = never. */
  lastUploadAt: number;
  message: string;
  canReadMedia: boolean;
  /** The Android permission to ask for. */
  permission: string;
}

export interface NosSyncModule {
  loadCredentials(): Promise<Credentials | null>;
  saveCredentials(c: Credentials): Promise<void>;
  clearCredentials(): Promise<void>;
  /** New tokens unless sentWith is out of date already; null: the pairing is over. */
  refreshAfter(sentWith: string): Promise<Credentials | null>;
  pinFile(shareId: string, path: string): Promise<void>;
  pinFolder(shareId: string, path: string): Promise<void>;
  /** Removes the copies from this phone only; the files stay on the NAS. */
  unpin(shareId: string, path: string): Promise<void>;
  listPins(): Promise<Pins>;
  syncNow(): Promise<void>;
  getCameraUpload(): Promise<CameraUpload>;
  setCameraUpload(
    c: Pick<CameraUpload, 'enabled' | 'shareId' | 'folder' | 'wifiOnly'>,
  ): Promise<void>;
  openFile(shareId: string, path: string): Promise<void>;
}

export const nativeSync: NosSyncModule | undefined = NativeModules.NosSync;

/** Whether this build keeps files on the phone (Android, for now). */
export function offlineAvailable(): boolean {
  return nativeSync !== undefined;
}
