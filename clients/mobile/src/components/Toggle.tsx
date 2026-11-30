/**
 * A switch with its label, saying "On" or "Off" in words beside the track
 * (the track alone is not the state). Ink and rule only, no hue.
 */

import React from 'react';
import {Switch, Text, View} from 'react-native';

import {
  metrics,
  Palette,
  type,
  usePalette,
  useThemedStyles,
} from '../theme/theme';

interface ToggleProps {
  label: string;
  /** One line under the label: what turning it on does. */
  detail?: string;
  value: boolean;
  onChange: (on: boolean) => void;
  disabled?: boolean;
}

export function Toggle({
  label,
  detail,
  value,
  onChange,
  disabled,
}: ToggleProps): React.JSX.Element {
  const p = usePalette();
  const styles = useThemedStyles(toggleStyles);
  const word = value ? 'On' : 'Off';
  return (
    <View style={styles.row}>
      <View style={styles.text}>
        <Text style={styles.label}>{label}</Text>
        {detail ? <Text style={styles.detail}>{detail}</Text> : null}
      </View>
      <Text style={styles.word} importantForAccessibility="no">
        {word}
      </Text>
      <Switch
        accessibilityLabel={label}
        accessibilityHint={detail}
        value={value}
        onValueChange={onChange}
        disabled={disabled}
        trackColor={{false: p.rule, true: p.main}}
        thumbColor={p.page}
        ios_backgroundColor={p.rule}
      />
    </View>
  );
}

const toggleStyles = (p: Palette) => ({
  row: {
    flexDirection: 'row' as const,
    alignItems: 'center' as const,
    gap: metrics.space3,
    minHeight: metrics.target + metrics.space1,
    paddingVertical: metrics.space3,
    paddingHorizontal: metrics.gutter,
    borderBottomWidth: metrics.hair,
    borderBottomColor: p.hairline,
    backgroundColor: p.page,
  },
  text: {flex: 1, gap: metrics.space1},
  label: {...type.small, color: p.ink},
  detail: {...type.fine, color: p.ink2},
  word: {...type.label, color: p.ink2},
});
