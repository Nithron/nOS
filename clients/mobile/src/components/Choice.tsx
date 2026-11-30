/**
 * The identity's switch (DESIGN-V3 section 8): a frame with a 1 px edge and
 * 8 px corners holding worded options; the chosen one filled ink with page
 * text, the others ink-2 on the ground. No knob, no pill, no shadow, no
 * animation: the change is instant. Every on/off is one (Off | On, in the
 * mono face), and so is a choice between two views (All files | On this
 * phone). At least 48 dp high.
 */

import React from 'react';
import {Pressable, Text, View} from 'react-native';

import {
  fonts,
  metrics,
  Palette,
  type,
  usePalette,
  useThemedStyles,
} from '../theme/theme';

/** The identity's minimum for this control. */
const CHOICE_HEIGHT = 48;

export interface ChoiceOption<T extends string> {
  value: T;
  label: string;
}

interface ChoiceProps<T extends string> {
  options: ChoiceOption<T>[];
  value: T;
  onChange: (value: T) => void;
  /** What the choice is about, for screen readers. */
  accessibilityLabel: string;
  /** Words in the mono face (Off, On) rather than the sans. */
  mono?: boolean;
  /** As wide as its row. */
  fill?: boolean;
  disabled?: boolean;
}

export function Choice<T extends string>({
  options,
  value,
  onChange,
  accessibilityLabel,
  mono,
  fill,
  disabled,
}: ChoiceProps<T>): React.JSX.Element {
  const p = usePalette();
  const styles = useThemedStyles(choiceStyles);
  return (
    <View
      accessibilityRole="radiogroup"
      accessibilityLabel={accessibilityLabel}
      style={[styles.frame, fill && styles.fill, disabled && styles.disabled]}>
      {options.map((o, i) => {
        const chosen = o.value === value;
        return (
          <Pressable
            key={o.value}
            accessibilityRole="radio"
            accessibilityLabel={o.label}
            accessibilityState={{selected: chosen, checked: chosen, disabled}}
            disabled={disabled || chosen}
            onPress={() => onChange(o.value)}
            style={[
              styles.option,
              fill && styles.optionFill,
              i > 0 && styles.divided,
              chosen && {backgroundColor: p.ink},
            ]}>
            <Text
              style={[
                mono ? styles.mono : styles.sans,
                {color: chosen ? p.page : p.ink2},
              ]}>
              {o.label}
            </Text>
          </Pressable>
        );
      })}
    </View>
  );
}

interface OnOffProps {
  /** What is on or off: the row's title. */
  label: string;
  value: boolean;
  onChange: (on: boolean) => void;
  disabled?: boolean;
}

/** An on/off: Off | On in the frame, read out as a switch. */
export function OnOff({
  label,
  value,
  onChange,
  disabled,
}: OnOffProps): React.JSX.Element {
  const styles = useThemedStyles(choiceStyles);
  return (
    <View
      accessible
      accessibilityRole="switch"
      accessibilityLabel={label}
      accessibilityState={{checked: value, disabled}}
      accessibilityActions={[{name: 'activate'}]}
      onAccessibilityAction={() => !disabled && onChange(!value)}
      style={styles.onOff}>
      <Choice
        options={[
          {value: 'off', label: 'Off'},
          {value: 'on', label: 'On'},
        ]}
        value={value ? 'on' : 'off'}
        onChange={v => onChange(v === 'on')}
        accessibilityLabel={label}
        mono
        disabled={disabled}
      />
    </View>
  );
}

const choiceStyles = (p: Palette) => ({
  frame: {
    flexDirection: 'row' as const,
    borderWidth: metrics.hair,
    borderColor: p.edge,
    borderRadius: metrics.radiusControl,
    overflow: 'hidden' as const,
    minHeight: CHOICE_HEIGHT,
    alignSelf: 'flex-start' as const,
  },
  fill: {alignSelf: 'stretch' as const},
  disabled: {opacity: 0.5},
  option: {
    minWidth: CHOICE_HEIGHT,
    paddingHorizontal: metrics.space3,
    alignItems: 'center' as const,
    justifyContent: 'center' as const,
    backgroundColor: p.page,
  },
  optionFill: {flex: 1},
  divided: {borderLeftWidth: metrics.hair, borderLeftColor: p.edge},
  sans: {...type.small, fontFamily: fonts.sans},
  mono: {...type.mono},
  onOff: {alignSelf: 'center' as const},
});
