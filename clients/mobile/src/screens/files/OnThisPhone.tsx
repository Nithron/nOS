/**
 * "On this phone": the pinned files, each with its state and size; a
 * downloaded one opens in another app, a conflict opens Conflicts, a failed
 * one has "Try again". Removing one deletes only the copy on this phone.
 */

import React, {useState} from 'react';
import {FlatList, Pressable, Text, View} from 'react-native';
import {useNavigation} from '@react-navigation/native';
import {BottomTabNavigationProp} from '@react-navigation/bottom-tabs';

import {nativeSync, PinnedFile} from '../../native/sync';
import {usePins} from '../../sync/usePins';
import {useSyncStore} from '../../stores/syncStore';
import {MainTabsParamList} from '../../navigation/RootNavigator';
import {Button} from '../../components/Button';
import {ConfirmDialog} from '../../components/ConfirmDialog';
import {EmptyState} from '../../components/layout';
import {PinStateLine, pinStateWords} from '../../components/PinState';
import {SyncIcon} from '../../components/icons';
import {Toolbar} from '../../components/Refresh';
import {showToast} from '../../components/Toast';
import {Working} from '../../components/pixel';
import {errorMessage} from '../../stores/authStore';
import {countOf, fileName, formatBytes} from '../../utils/format';
import {metrics, Palette, type, useThemedStyles} from '../../theme/theme';

export function OnThisPhone(): React.JSX.Element {
  const styles = useThemedStyles(phoneStyles);
  const navigation =
    useNavigation<BottomTabNavigationProp<MainTabsParamList>>();
  const {pins, reload, loaded} = usePins();
  const {shares} = useSyncStore();
  const [removing, setRemoving] = useState<PinnedFile | null>(null);
  const [busy, setBusy] = useState(false);

  const shareName = (id: string) =>
    shares.find(s => s.share_id === id)?.share_name ?? 'A share';

  const syncNow = async () => {
    try {
      await nativeSync?.syncNow();
      showToast('notice', 'Syncing the files on this phone.');
    } catch (e) {
      showToast('failed', `Couldn't start the sync. ${errorMessage(e)}`);
    }
  };

  const open = async (f: PinnedFile) => {
    if (f.state === 'conflict') {
      navigation.navigate('Conflicts');
      return;
    }
    try {
      await nativeSync?.openFile(f.shareId, f.path);
    } catch (e) {
      showToast('failed', errorMessage(e));
    }
  };

  const remove = async () => {
    if (!removing) {
      return;
    }
    setBusy(true);
    try {
      // A file kept with its folder goes with the folder.
      await nativeSync?.unpin(
        removing.shareId,
        removing.folder || removing.path,
      );
      await reload();
      setRemoving(null);
    } catch (e) {
      showToast('failed', errorMessage(e));
    } finally {
      setBusy(false);
    }
  };

  const renderFile = ({item}: {item: PinnedFile}) => (
    <View style={styles.row}>
      <Pressable
        style={({pressed}) => [styles.main, pressed && styles.pressed]}
        accessibilityRole="button"
        accessibilityLabel={`${fileName(item.path)}, ${shareName(
          item.shareId,
        )}, ${pinStateWords(item)}, ${formatBytes(item.size)}`}
        onPress={() => open(item)}>
        <View style={styles.text}>
          <Text style={styles.name} numberOfLines={2}>
            {fileName(item.path)}
          </Text>
          <Text style={styles.where} numberOfLines={1}>
            {`${shareName(item.shareId)}/${item.path}`}
          </Text>
          <PinStateLine file={item} />
        </View>
        <Text style={styles.size}>
          {item.size > 0 ? formatBytes(item.size) : ''}
        </Text>
      </Pressable>
      <View style={styles.actions}>
        {item.state === 'failed' ? (
          <Button kind="line" label="Try again" onPress={syncNow} />
        ) : null}
        <Button
          kind="line"
          label="Remove from this phone"
          onPress={() => setRemoving(item)}
        />
      </View>
    </View>
  );

  const removingWhat = removing?.folder
    ? `the folder ${fileName(removing.folder)}`
    : removing
    ? fileName(removing.path)
    : '';

  return (
    <View style={styles.screen}>
      <Toolbar
        fact={
          loaded && pins.files.length > 0
            ? countOf(pins.files.length, 'file', 'files')
            : undefined
        }>
        <Button
          kind="line"
          label="Sync now"
          icon={SyncIcon}
          onPress={syncNow}
        />
      </Toolbar>
      <FlatList
        data={pins.files}
        keyExtractor={f => `${f.shareId}/${f.path}`}
        renderItem={renderFile}
        ListEmptyComponent={
          loaded ? (
            <EmptyState
              title="Nothing on this phone."
              text="Open a file or a folder and turn on Keep on this phone. It is downloaded, and kept up to date with the NAS."
            />
          ) : (
            <View style={styles.loading}>
              <Working>Loading the files on this phone</Working>
            </View>
          )
        }
      />
      <ConfirmDialog
        visible={removing !== null}
        title={`Remove ${removingWhat} from this phone?`}
        message="Only the copy on this phone is deleted. The files stay on the NAS."
        actions={[{label: 'Remove from this phone', onPress: remove}]}
        onCancel={() => setRemoving(null)}
        busy={busy}
      />
    </View>
  );
}

const phoneStyles = (p: Palette) => ({
  screen: {flex: 1, backgroundColor: p.page},
  loading: {padding: metrics.gutter},
  row: {borderBottomWidth: metrics.hair, borderBottomColor: p.hairline},
  main: {
    flexDirection: 'row' as const,
    alignItems: 'flex-start' as const,
    gap: metrics.space3,
    paddingVertical: metrics.space3,
    paddingHorizontal: metrics.gutter,
  },
  pressed: {backgroundColor: p.pressed},
  text: {flex: 1, gap: metrics.space1},
  name: {...type.small, color: p.ink},
  where: {...type.label, color: p.ink2},
  size: {...type.mono, color: p.ink, textAlign: 'right' as const, minWidth: 64},
  actions: {
    flexDirection: 'row' as const,
    flexWrap: 'wrap' as const,
    gap: metrics.space2,
    paddingHorizontal: metrics.gutter,
    paddingBottom: metrics.space3,
  },
});
