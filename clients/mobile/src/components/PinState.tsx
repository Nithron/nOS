/**
 * A pinned file's state, as the UI direction says: "Downloaded" in plain
 * ink-2 (no mark, no green); running mark and words while it moves, the
 * percentage in the mono face; the warning mark for a conflict; the failed
 * mark, the words and "Try again" for a failure.
 */

import React from 'react';
import {Text, View} from 'react-native';

import {PinnedFile} from '../native/sync';
import {StatusMark} from './pixel';
import {metrics, Palette, type, useThemedStyles} from '../theme/theme';

/** The words for a state, for the line and for screen readers. */
export function pinStateWords(
  f: Pick<PinnedFile, 'state' | 'progress' | 'message'>,
): string {
  switch (f.state) {
    case 'downloaded':
      return 'Downloaded';
    case 'downloading':
      return `Downloading ${f.progress}%`;
    case 'uploading':
      return 'Changed here, uploading';
    case 'conflict':
      return 'Conflict';
    case 'failed':
      return f.message ? `Failed. ${f.message}` : 'Failed';
    default:
      return 'Waiting to download';
  }
}

export function PinStateLine({
  file,
}: {
  file: Pick<PinnedFile, 'state' | 'progress' | 'message'>;
}): React.JSX.Element {
  const styles = useThemedStyles(pinStyles);
  switch (file.state) {
    case 'downloaded':
      return <Text style={styles.plain}>Downloaded</Text>;
    case 'downloading':
      return (
        <StatusMark state="running">
          <Text>
            Downloading{' '}
            <Text style={styles.figures}>{`${file.progress}%`}</Text>
          </Text>
        </StatusMark>
      );
    case 'uploading':
      return <StatusMark state="running">Changed here, uploading</StatusMark>;
    case 'conflict':
      return <StatusMark state="warning">Conflict</StatusMark>;
    case 'failed':
      return <StatusMark state="failed">{pinStateWords(file)}</StatusMark>;
    default:
      return (
        <View>
          <StatusMark state="running">Waiting to download</StatusMark>
        </View>
      );
  }
}

const pinStyles = (p: Palette) => ({
  plain: {...type.small, color: p.ink2},
  figures: {...type.mono, color: p.ink},
  gap: {gap: metrics.space1},
});
