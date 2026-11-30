/**
 * A two-way switch between two views of one list ("All files" / "On this
 * phone"): words, the chosen one in ink over a 2 px rule, the other in ink-2.
 */

import React from 'react';
import {Pressable, Text, View} from 'react-native';

import {IconComponent} from './icons';
import {
  metrics,
  Palette,
  type,
  usePalette,
  useThemedStyles,
} from '../theme/theme';

export interface TwoWayOption<T extends string> {
  value: T;
  label: string;
  /** Always beside its words, never alone. */
  icon?: IconComponent;
}

interface TwoWayProps<T extends string> {
  options: [TwoWayOption<T>, TwoWayOption<T>];
  value: T;
  onChange: (value: T) => void;
}

export function TwoWay<T extends string>({
  options,
  value,
  onChange,
}: TwoWayProps<T>): React.JSX.Element {
  const p = usePalette();
  const styles = useThemedStyles(twoWayStyles);
  return (
    <View style={styles.bar} accessibilityRole="tablist">
      {options.map(o => {
        const chosen = o.value === value;
        const Icon = o.icon;
        return (
          <Pressable
            key={o.value}
            accessibilityRole="tab"
            accessibilityState={{selected: chosen}}
            onPress={() => onChange(o.value)}
            style={({pressed}) => [
              styles.option,
              chosen && styles.chosen,
              pressed && styles.pressed,
            ]}>
            {Icon?.drawn ? <Icon color={chosen ? p.ink : p.ink2} /> : null}
            <Text style={[styles.label, chosen && styles.chosenLabel]}>
              {o.label}
            </Text>
          </Pressable>
        );
      })}
    </View>
  );
}

const twoWayStyles = (p: Palette) => ({
  bar: {
    flexDirection: 'row' as const,
    borderBottomWidth: metrics.hair,
    borderBottomColor: p.hairline,
    backgroundColor: p.page,
  },
  option: {
    flex: 1,
    flexDirection: 'row' as const,
    alignItems: 'center' as const,
    justifyContent: 'center' as const,
    gap: metrics.space2,
    minHeight: metrics.target,
    borderBottomWidth: 2,
    borderBottomColor: 'transparent',
  },
  chosen: {borderBottomColor: p.main},
  pressed: {backgroundColor: p.pressed},
  label: {...type.small, color: p.ink2},
  chosenLabel: {...type.strong, color: p.ink},
});
