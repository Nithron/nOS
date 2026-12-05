/**
 * Camera upload in Settings: new photos and videos go to a share's folder
 * (<folder>/YYYY/MM), on Wi-Fi only unless that is turned off. Nothing is
 * ever deleted from the phone. The heading carries no icon; the switches
 * say On or Off in words.
 */

import React, {useCallback, useState} from 'react';
import {
  PermissionsAndroid,
  Platform,
  Pressable,
  Text,
  View,
} from 'react-native';
import {useFocusEffect} from '@react-navigation/native';

import {CameraUpload, nativeSync} from '../native/sync';
import {useSyncStore} from '../stores/syncStore';
import {errorMessage} from '../stores/authStore';
import {Button} from './Button';
import {Field} from './Field';
import {Group, InfoRow} from './layout';
import {StatusMark} from './pixel';
import {CameraUploadIcon, CheckIcon} from './icons';
import {showToast} from './Toast';
import {Toggle} from './Toggle';
import {formatDateTime} from '../utils/datetime';
import {countOf} from '../utils/format';
import {
  metrics,
  Palette,
  type,
  usePalette,
  useThemedStyles,
} from '../theme/theme';

/** Asks for the photos and videos (both, on Android 13 and later). */
async function mayReadMedia(): Promise<boolean> {
  if (Platform.OS !== 'android') {
    // iOS asks for the photos itself when camera upload is turned on.
    return true;
  }
  const P = PermissionsAndroid.PERMISSIONS;
  const wanted =
    typeof Platform.Version === 'number' && Platform.Version >= 33
      ? [P.READ_MEDIA_IMAGES, P.READ_MEDIA_VIDEO]
      : [P.READ_EXTERNAL_STORAGE];
  const got = await PermissionsAndroid.requestMultiple(wanted);
  return wanted.every(w => got[w] === PermissionsAndroid.RESULTS.GRANTED);
}

export function CameraUploadSettings(): React.JSX.Element | null {
  const p = usePalette();
  const styles = useThemedStyles(cameraStyles);
  const {shares, refreshShares} = useSyncStore();
  const [s, setS] = useState<CameraUpload | null>(null);
  const [folder, setFolder] = useState('');

  const load = useCallback(async () => {
    if (!nativeSync) {
      return;
    }
    const c = await nativeSync.getCameraUpload();
    setS(c);
    setFolder(c.folder);
  }, []);

  useFocusEffect(
    useCallback(() => {
      load();
      refreshShares().catch(() => undefined); // the share list; its error shows in Files
    }, [load, refreshShares]),
  );

  if (!nativeSync || !s) {
    return null;
  }
  const sync = nativeSync;

  const save = async (next: Partial<CameraUpload>) => {
    const merged = {...s, ...next};
    try {
      await sync.setCameraUpload({
        enabled: merged.enabled,
        shareId: merged.shareId,
        folder: merged.folder,
        wifiOnly: merged.wifiOnly,
      });
      await load();
    } catch (e) {
      showToast('failed', errorMessage(e));
    }
  };

  const turn = async (on: boolean) => {
    if (on) {
      if (!(await mayReadMedia())) {
        showToast(
          'warning',
          'Camera upload needs to read photos and videos. Allow it in the phone settings.',
        );
        return;
      }
      const shareId = s.shareId || shares[0]?.share_id || '';
      if (!shareId) {
        showToast('warning', 'There is no share to upload to yet.');
        return;
      }
      return save({enabled: true, shareId});
    }
    return save({enabled: false});
  };

  const cleanFolder = folder.trim().replace(/^\/+|\/+$/g, '');

  return (
    <Group label="Camera upload">
      <Toggle
        label="Upload new photos and videos"
        icon={CameraUploadIcon}
        detail="To a folder on the NAS. Nothing is deleted from this phone."
        value={s.enabled}
        onChange={turn}
      />
      {s.enabled ? (
        <View>
          <Text style={styles.sub}>Share</Text>
          {/* A choice list: the check on the chosen share. */}
          {shares.map(sh => {
            const chosen = sh.share_id === s.shareId;
            return (
              <Pressable
                key={sh.share_id}
                accessibilityRole="radio"
                accessibilityState={{selected: chosen, checked: chosen}}
                onPress={() => save({shareId: sh.share_id})}
                style={({pressed}) => [
                  styles.choice,
                  pressed && styles.pressed,
                ]}>
                <Text style={styles.shareName}>{sh.share_name}</Text>
                {chosen ? <CheckIcon color={p.ink} /> : null}
              </Pressable>
            );
          })}
          <View style={styles.field}>
            <Field
              label="Folder"
              mono
              help="Photos go in it by year and month, as Camera/2026/11."
              value={folder}
              onChangeText={setFolder}
              autoCapitalize="none"
              autoCorrect={false}
              maxLength={200}
            />
            {cleanFolder !== s.folder ? (
              <Button
                kind="line"
                label="Save the folder"
                onPress={() => save({folder: cleanFolder})}
              />
            ) : null}
          </View>
          <Toggle
            label="Wi-Fi only"
            detail={
              s.wifiOnly
                ? 'On mobile data, uploads wait for Wi-Fi.'
                : 'Uploads also use mobile data.'
            }
            value={s.wifiOnly}
            onChange={on => save({wifiOnly: on})}
          />
          <InfoRow
            label="Last upload"
            value={
              s.lastUploadAt > 0 ? formatDateTime(s.lastUploadAt) : 'None yet'
            }
          />
          <InfoRow
            label="Uploaded"
            value={countOf(s.uploaded, 'photo or video', 'photos and videos')}
          />
          {s.message ? (
            <View style={styles.field}>
              <StatusMark state="warning">{s.message}</StatusMark>
            </View>
          ) : null}
        </View>
      ) : null}
    </Group>
  );
}

const cameraStyles = (p: Palette) => ({
  sub: {
    ...type.fieldLabel,
    color: p.ink2,
    paddingHorizontal: metrics.gutter,
    paddingTop: metrics.space3,
    paddingBottom: metrics.space1,
  },
  choice: {
    flexDirection: 'row' as const,
    alignItems: 'center' as const,
    justifyContent: 'space-between' as const,
    minHeight: metrics.target,
    paddingHorizontal: metrics.gutter,
    borderBottomWidth: metrics.hair,
    borderBottomColor: p.hairline,
  },
  pressed: {backgroundColor: p.pressed},
  shareName: {...type.small, color: p.ink},
  field: {padding: metrics.gutter, gap: metrics.space2},
});
