/**
 * "Keep on this phone" for a file or a folder: the identity's Off | On
 * switch, its description saying what it does or, once on, the file's state
 * (no row of its own). Turning it off asks first, and says that only the
 * copy on this phone goes.
 */

import React, {useState} from 'react';
import {View} from 'react-native';

import {nativeSync, offlineAvailable} from '../native/sync';
import {pinOf, usePins} from '../sync/usePins';
import {errorMessage} from '../stores/authStore';
import {ConfirmDialog} from './ConfirmDialog';
import {PinStateLine} from './PinState';
import {showToast} from './Toast';
import {KeepOnDeviceIcon} from './icons';
import {Toggle} from './Toggle';
import {fileName} from '../utils/format';

interface KeepOnPhoneProps {
  shareId: string;
  path: string;
  isDir: boolean;
}

export function KeepOnPhone({
  shareId,
  path,
  isDir,
}: KeepOnPhoneProps): React.JSX.Element | null {
  const {pins, reload} = usePins();
  const [asking, setAsking] = useState(false);
  const [busy, setBusy] = useState(false);
  if (!offlineAvailable() || !nativeSync) {
    return null;
  }
  const sync = nativeSync;
  const {pinned, byFolder, file} = pinOf(pins, shareId, path);

  const turnOn = async () => {
    try {
      await (isDir
        ? sync.pinFolder(shareId, path)
        : sync.pinFile(shareId, path));
      await reload();
    } catch (e) {
      showToast('failed', errorMessage(e));
    }
  };

  const turnOff = async () => {
    setBusy(true);
    try {
      await sync.unpin(shareId, path);
      await reload();
      setAsking(false);
    } catch (e) {
      showToast('failed', errorMessage(e));
    } finally {
      setBusy(false);
    }
  };

  // Once a file is kept, its description is its state: "Downloaded and
  // kept up to date" in plain words, or the mark and words of anything else.
  const detail = byFolder ? (
    `Kept with the folder ${fileName(byFolder)}.`
  ) : file && !isDir && file.state !== 'downloaded' ? (
    <PinStateLine file={file} />
  ) : pinned ? (
    isDir ? (
      'Every file in it is downloaded and kept up to date with the NAS.'
    ) : (
      'Downloaded and kept up to date with the NAS.'
    )
  ) : isDir ? (
    'Downloads every file in it and keeps them up to date with the NAS.'
  ) : (
    'Downloads it and keeps it up to date with the NAS.'
  );

  return (
    <View>
      <Toggle
        label="Keep on this phone"
        icon={KeepOnDeviceIcon}
        detail={detail}
        value={pinned}
        disabled={byFolder !== null}
        onChange={on => (on ? turnOn() : setAsking(true))}
      />
      <ConfirmDialog
        visible={asking}
        title={`Remove ${isDir ? 'this folder' : 'this file'} from this phone?`}
        message="Only the copy on this phone is deleted. The files stay on the NAS."
        actions={[{label: 'Remove from this phone', onPress: turnOff}]}
        onCancel={() => setAsking(false)}
        busy={busy}
      />
    </View>
  );
}
