/**
 * A row with an on/off: what it does in words, and the identity's Off | On
 * switch (Choice.tsx) beside it, centred on the row.
 */

import React, {ReactNode} from 'react';
import {Text, View} from 'react-native';

import {OnOff} from './Choice';
import {metrics, Palette, type, useThemedStyles} from '../theme/theme';

interface ToggleProps {
  /** What is on: "Keep on this phone", "Upload new photos and videos". */
  label: string;
  /** Under the label: what turning it on does, or its state now. */
  detail?: ReactNode;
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
  const styles = useThemedStyles(toggleStyles);
  return (
    <View style={styles.row}>
      <View style={styles.text}>
        <Text style={styles.label}>{label}</Text>
        {typeof detail === 'string' ? (
          <Text style={styles.detail}>{detail}</Text>
        ) : (
          detail ?? null
        )}
      </View>
      <OnOff
        label={label}
        value={value}
        onChange={onChange}
        disabled={disabled}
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
});
