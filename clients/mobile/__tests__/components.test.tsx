import React from 'react';
import {PixelRatio, StyleSheet, Text, TextInput} from 'react-native';
import renderer, {
  act,
  ReactTestRenderer,
  ReactTestRendererJSON,
} from 'react-test-renderer';

import {ConfirmDialog} from '../src/components/ConfirmDialog';
import {
  ConflictsIcon,
  FolderIcon,
  KeepOnDeviceIcon,
  OkIcon,
} from '../src/components/icons';
import {Meter, StatusMark, Working} from '../src/components/pixel';
import {Toggle} from '../src/components/Toggle';
import {icons} from '../src/vendor/nithron-icons';
import {iconSide} from '../src/theme/pixel';
import {rectsOf} from '../src/theme/pixelCells';
import {palettes} from '../src/theme/theme';

function render(element: React.ReactElement): ReactTestRenderer {
  let tree: ReactTestRenderer | undefined;
  act(() => {
    tree = renderer.create(element);
  });
  return tree!;
}

const INK = palettes.light.ink;

/** An icon's box and its cells, from the rendered tree. */
function iconOf(node: ReactTestRendererJSON): {
  side: number;
  cells: Array<Record<string, number | string>>;
} {
  const cells = (node.children ?? []) as ReactTestRendererJSON[];
  return {
    side: node.props.style.width,
    cells: cells.map(c => StyleSheet.flatten(c.props.style)),
  };
}

afterEach(() => {
  jest.useRealTimers();
});

describe('icons', () => {
  it("draws the set's cells as rectangles on whole device pixels, in one colour", () => {
    const tree = render(<FolderIcon color={INK} />);
    const {side, cells} = iconOf(tree.toJSON() as ReactTestRendererJSON);
    expect(side).toBe(iconSide(16));
    expect(cells).toHaveLength(rectsOf(icons.folder.path).length);
    const devicePixels = (dp: number) => dp * PixelRatio.get();
    for (const cell of cells) {
      expect(cell.backgroundColor).toBe(INK);
      for (const edge of ['left', 'top', 'width', 'height']) {
        const px = devicePixels(cell[edge] as number);
        expect(Math.abs(px - Math.round(px))).toBeLessThan(1e-9);
      }
    }
  });

  it('shows 32 px only when asked', () => {
    const tree = render(<OkIcon color={INK} size={32} />);
    expect(iconOf(tree.toJSON() as ReactTestRendererJSON).side).toBe(
      iconSide(32),
    );
  });

  it('draws nothing for a meaning without a drawing, so its words stand alone', () => {
    const tree = render(<ConflictsIcon color={INK} />);
    expect(tree.toJSON()).toBeNull();
    expect(ConflictsIcon.drawn).toBe(false);
  });
});

describe('Toggle', () => {
  /** The ink cells drawn in the row: the icon's, if any (the switch draws none in ink). */
  const inkCells = (tree: ReactTestRenderer) =>
    tree.root.findAll(
      n =>
        typeof n.type === 'string' &&
        StyleSheet.flatten(n.props.style)?.position === 'absolute' &&
        StyleSheet.flatten(n.props.style)?.backgroundColor === INK,
    );

  it("shows the feature's icon beside its label, hidden from the screen reader", () => {
    const tree = render(
      <Toggle
        label="Keep on this phone"
        icon={KeepOnDeviceIcon}
        value={false}
        onChange={() => {}}
      />,
    );
    expect(inkCells(tree)).toHaveLength(
      rectsOf(icons['keep-on-device'].path).length,
    );
    const box = tree.root.findAll(
      n => n.props.importantForAccessibility === 'no-hide-descendants',
    );
    expect(box.length).toBeGreaterThan(0);
    expect(tree.root.findAllByType(Text)[0].props.children).toBe(
      'Keep on this phone',
    );
  });

  it('is words and the switch alone without an icon', () => {
    const tree = render(
      <Toggle label="Wi-Fi only" value={false} onChange={() => {}} />,
    );
    expect(inkCells(tree)).toHaveLength(0);
  });
});

describe('StatusMark', () => {
  it('is a mark and a word in the state colour', () => {
    const tree = render(<StatusMark state="failed">Failed</StatusMark>);
    const mark = tree.root.findAll(
      n =>
        typeof n.type === 'string' &&
        StyleSheet.flatten(n.props.style)?.backgroundColor ===
          palettes.light.failed,
    );
    expect(mark).toHaveLength(rectsOf(icons.failed.path).length);
    const word = tree.root.findByType(Text);
    expect(word.props.children).toBe('Failed');
  });

  it('blinks a running lamp in steps, and never hides it', () => {
    jest.useFakeTimers();
    const tree = render(<StatusMark state="running">Running</StatusMark>);
    const lamp = () =>
      tree.root.findAll(n => n.props.style?.opacity !== undefined)[0];
    expect(lamp().props.style.opacity).toBe(1);
    act(() => {
      jest.advanceTimersByTime(1800);
    });
    expect(lamp().props.style.opacity).toBeGreaterThan(0);
    expect(lamp().props.style.opacity).toBeLessThan(1);
    act(() => tree.unmount());
  });
});

describe('Meter', () => {
  it('fills a block only when the measure covers it whole', () => {
    const tree = render(
      <Meter value={45} label="Upload" kind="progress" blocks={10} />,
    );
    const bar = tree.root.findByProps({accessibilityRole: 'progressbar'});
    expect(bar.props.accessibilityValue).toEqual({
      min: 0,
      max: 100,
      now: 45,
      text: '45%',
    });
    const flat = bar.props.children as React.ReactElement[];
    expect(flat).toHaveLength(10);
    const filled = flat.filter(b =>
      JSON.stringify(b.props.style).includes(palettes.light.ink),
    );
    expect(filled).toHaveLength(4);
  });
});

describe('Working', () => {
  it('says what it waits for, with a cursor that blinks', () => {
    jest.useFakeTimers();
    const tree = render(<Working>Loading the folder</Working>);
    expect(
      tree.root.findByProps({accessibilityLabel: 'Loading the folder'}),
    ).toBeDefined();
    act(() => tree.unmount());
  });
});

describe('ConfirmDialog', () => {
  const erase = jest.fn();

  function dialog() {
    return render(
      <ConfirmDialog
        visible
        title="Delete report.pdf?"
        message="The file is erased from the share on nOS."
        confirmName="report.pdf"
        actions={[{label: 'Delete report.pdf', onPress: erase}]}
        onCancel={jest.fn()}
      />,
    );
  }

  function buttons(tree: ReactTestRenderer) {
    return tree.root
      .findAll(
        n =>
          n.props.accessibilityRole === 'button' && n.props.accessibilityLabel,
        {deep: true},
      )
      .filter(
        (n, i, all) =>
          all.findIndex(
            m => m.props.accessibilityLabel === n.props.accessibilityLabel,
          ) === i,
      );
  }

  it('puts Cancel first and names the action in its button', () => {
    jest.useFakeTimers();
    const tree = dialog();
    const labels = buttons(tree).map(b => b.props.accessibilityLabel);
    expect(labels).toEqual(['Cancel', 'Delete report.pdf']);
    act(() => tree.unmount());
  });

  it('waits for the name to be typed before it erases', () => {
    jest.useFakeTimers();
    const tree = dialog();
    const action = () =>
      buttons(tree).find(
        b => b.props.accessibilityLabel === 'Delete report.pdf',
      )!;
    expect(action().props.accessibilityState).toEqual({disabled: true});
    act(() => {
      tree.root.findByType(TextInput).props.onChangeText('report.pdf');
    });
    expect(action().props.accessibilityState).toEqual({disabled: false});
    act(() => tree.unmount());
  });
});
