/**
 * The pinned files and folders, read again every few seconds while a screen
 * shows them (the background jobs change their state).
 */

import {useCallback, useState} from 'react';
import {useFocusEffect} from '@react-navigation/native';

import {nativeSync, PinnedFile, Pins} from '../native/sync';

/** How often a visible list asks for the pins' state again. */
const POLL_MS = 2000;

const NONE: Pins = {files: [], folders: []};

export function usePins(): {
  pins: Pins;
  reload: () => Promise<void>;
  loaded: boolean;
} {
  const [pins, setPins] = useState<Pins>(NONE);
  const [loaded, setLoaded] = useState(false);

  const reload = useCallback(async () => {
    if (!nativeSync) {
      return;
    }
    try {
      setPins(await nativeSync.listPins());
    } finally {
      setLoaded(true);
    }
  }, []);

  useFocusEffect(
    useCallback(() => {
      reload();
      const id = setInterval(reload, POLL_MS);
      return () => clearInterval(id);
    }, [reload]),
  );

  return {pins, reload, loaded};
}

/** Whether path on shareId is kept on this phone: on its own, or in a pinned folder. */
export function pinOf(
  pins: Pins,
  shareId: string,
  path: string,
): {pinned: boolean; byFolder: string | null; file: PinnedFile | null} {
  const file =
    pins.files.find(f => f.shareId === shareId && f.path === path) ?? null;
  const folder = pins.folders.find(
    d =>
      d.shareId === shareId &&
      (path === d.path || path.startsWith(`${d.path}/`) || d.path === ''),
  );
  if (folder && folder.path !== path) {
    return {pinned: true, byFolder: folder.path, file};
  }
  return {pinned: file !== null || folder !== undefined, byFolder: null, file};
}
