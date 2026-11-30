/**
 * "Keep on this phone" for a file or a folder: a switch with On/Off in words,
 * the file's state under it. Turning it off asks first, and says that only
 * the copy on this phone goes.
 */

import React, {useState} from 'react';
import {View} from 'react-native';

import {nativeSync, offlineAvailable} from '../native/sync';
import {pinOf, usePins} from '../sync/usePins';
import {errorMessage} from '../stores/authStore';
import {ConfirmDialog} from './ConfirmDialog';
import {PinStateLine} from './PinState';
import {showToast} from './Toast';
import {Toggle} from './Toggle';
import {fileName} from '../utils/format';
import {metrics, Palette, useThemedStyles} from '../theme/theme';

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
  const styles = useThemedStyles(keepStyles);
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

  const detail = byFolder
    ? `Kept with the folder ${fileName(byFolder)}.`
    : isDir
    ? 'Every file in it is downloaded and kept up to date with the NAS.'
    : 'Downloaded and kept up to date with the NAS.';

  return (
    <View>
      <Toggle
        label="Keep on this phone"
        detail={detail}
        value={pinned}
        disabled={byFolder !== null}
        onChange={on => (on ? turnOn() : setAsking(true))}
      />
      {file && !isDir ? (
        <View style={styles.state}>
          <PinStateLine file={file} />
        </View>
      ) : null}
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

const keepStyles = (p: Palette) => ({
  state: {
    paddingHorizontal: metrics.gutter,
    paddingVertical: metrics.space3,
    borderBottomWidth: metrics.hair,
    borderBottomColor: p.hairline,
  },
});
