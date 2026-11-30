import {cellsOf, rectsOf} from '../src/theme/pixelCells';
import {GRID, icons, names} from '../src/vendor/nithron-icons';

/** The cells a list of rectangles covers, each counted once. */
function covered(path: string): Set<string> {
  const cells = new Set<string>();
  for (const r of rectsOf(path)) {
    for (let y = r.y; y < r.y + r.h; y++) {
      for (let x = r.x; x < r.x + r.w; x++) {
        const key = `${x},${y}`;
        expect(cells.has(key)).toBe(false); // no cell drawn twice
        cells.add(key);
      }
    }
  }
  return cells;
}

/** The area an outline encloses, from its corners (shoelace). */
function enclosedArea(path: string): number {
  let area = 0;
  for (const part of path.split('Z').filter(p => p.trim())) {
    const tokens = part.match(/[MHV]|\d+/g) ?? [];
    const points: Array<[number, number]> = [];
    let x = 0;
    let y = 0;
    for (let i = 0; i < tokens.length; i++) {
      if (tokens[i] === 'M') {
        x = Number(tokens[++i]);
        y = Number(tokens[++i]);
      } else if (tokens[i] === 'H') {
        x = Number(tokens[++i]);
      } else if (tokens[i] === 'V') {
        y = Number(tokens[++i]);
      }
      points.push([x, y]);
    }
    let twice = 0;
    points.forEach(([ax, ay], i) => {
      const [bx, by] = points[(i + 1) % points.length];
      twice += ax * by - bx * ay;
    });
    area += twice / 2;
  }
  return Math.abs(area);
}

describe('pixel cells', () => {
  it('fills a square outline with its cells', () => {
    expect(rectsOf('M1 2H4V4H1Z')).toEqual([{x: 1, y: 2, w: 3, h: 2}]);
  });

  it('leaves a hole wound the other way empty, as SVG fills it', () => {
    const ring = 'M0 0H4V4H0ZM1 1V3H3V1H1Z';
    const cells = cellsOf(ring);
    expect(cells[1][1]).toBe(false);
    expect(cells[2][2]).toBe(false);
    expect(cells[0][0]).toBe(true);
    expect(covered(ring).size).toBe(12);
  });

  it('draws the check icon cell for cell', () => {
    const cells = cellsOf(icons.check.path);
    const rows = cells.map(row => row.map(on => (on ? '#' : '.')).join(''));
    expect(rows.slice(4, 12)).toEqual([
      '............###.',
      '...........###..',
      '..........###...',
      '.........###....',
      '..###...###.....',
      '...###.###......',
      '....#####.......',
      '.....###........',
    ]);
    expect(rows[3]).toBe('................');
  });

  it('covers exactly the area of every icon in the set, inside its grid', () => {
    for (const name of names) {
      const {path} = icons[name];
      const cells = covered(path);
      expect([name, cells.size]).toEqual([name, enclosedArea(path)]);
      for (const key of cells) {
        const [x, y] = key.split(',').map(Number);
        expect(x >= 0 && x < GRID && y >= 0 && y < GRID).toBe(true);
      }
    }
  });

  it('refuses a drawing that is not whole cells', () => {
    expect(() => rectsOf('M0 0L4 4Z')).toThrow(/whole cells/);
    expect(() => rectsOf('M0.5 0H4V4H0Z')).toThrow(/whole cells/);
  });
});
