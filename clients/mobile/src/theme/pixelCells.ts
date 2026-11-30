/**
 * A pixel icon as its cells. The shared set draws each icon as outlines on
 * the 16 by 16 grid (M, H, V and Z, whole numbers only); filled as SVG
 * fills them (nonzero), they cover whole cells. An icon is shown as those
 * cells, merged into rectangles, so each lands on whole device pixels and
 * keeps its two colours: an SVG renderer smooths the edges into a grey
 * fringe (react-native-svg always does), a rectangle on the pixel grid
 * cannot.
 */
import {GRID} from '../vendor/nithron-icons';

/** A rectangle of cells: column, row, width and height, in cells. */
export interface CellRect {
  x: number;
  y: number;
  w: number;
  h: number;
}

type Point = readonly [number, number];

const WHOLE_CELLS = /^(?:\s*(?:[MHVZ]|\d+))*\s*$/;

/** The closed outlines of a drawing, as their corners. */
function outlines(path: string): Point[][] {
  if (!WHOLE_CELLS.test(path)) {
    throw new Error(
      `a pixel icon is drawn in whole cells (M, H, V, Z): ${path}`,
    );
  }
  const tokens = path.match(/[MHVZ]|\d+/g) ?? [];
  const parts: Point[][] = [];
  let current: Point[] = [];
  let x = 0;
  let y = 0;
  for (let i = 0; i < tokens.length; i++) {
    const token = tokens[i];
    if (token === 'Z') {
      parts.push(current);
      current = [];
      continue;
    }
    if (token === 'M') {
      x = Number(tokens[++i]);
      y = Number(tokens[++i]);
    } else if (token === 'H') {
      x = Number(tokens[++i]);
    } else {
      y = Number(tokens[++i]);
    }
    current.push([x, y]);
  }
  if (current.length) {
    parts.push(current);
  }
  return parts;
}

/**
 * How many times the outlines wind around a point (a ray to the right
 * crosses only their vertical edges; a cell's centre is never on an edge).
 */
function winding(parts: Point[][], px: number, py: number): number {
  let turns = 0;
  for (const corners of parts) {
    corners.forEach(([ax, ay], i) => {
      const [bx, by] = corners[(i + 1) % corners.length];
      if (
        ax === bx &&
        ax > px &&
        Math.min(ay, by) < py &&
        py < Math.max(ay, by)
      ) {
        turns += by > ay ? 1 : -1;
      }
    });
  }
  return turns;
}

/** The grid's cells, by row then column: true where the drawing fills it. */
export function cellsOf(path: string): boolean[][] {
  const parts = outlines(path);
  return Array.from({length: GRID}, (_, row) =>
    Array.from(
      {length: GRID},
      (__, col) => winding(parts, col + 0.5, row + 0.5) !== 0,
    ),
  );
}

/** Each row's runs of filled cells, as [first column, past the last). */
function runsOf(row: boolean[]): Array<[number, number]> {
  const runs: Array<[number, number]> = [];
  row.forEach((on, col) => {
    const last = runs[runs.length - 1];
    if (on && last && last[1] === col) {
      runs[runs.length - 1] = [last[0], col + 1];
    } else if (on) {
      runs.push([col, col + 1]);
    }
  });
  return runs;
}

const merged = new Map<string, readonly CellRect[]>();

/**
 * The drawing as few rectangles: each row's runs, a run joined to the one
 * above it when they span the same columns. Kept per drawing.
 */
export function rectsOf(path: string): readonly CellRect[] {
  const known = merged.get(path);
  if (known) {
    return known;
  }
  const done: CellRect[] = [];
  let open = new Map<string, CellRect>();
  cellsOf(path).forEach((row, y) => {
    const next = new Map<string, CellRect>();
    for (const [x0, x1] of runsOf(row)) {
      const key = `${x0}:${x1}`;
      const above = open.get(key);
      next.set(
        key,
        above ? {...above, h: above.h + 1} : {x: x0, y, w: x1 - x0, h: 1},
      );
      open.delete(key);
    }
    open.forEach(rect => done.push(rect));
    open = next;
  });
  open.forEach(rect => done.push(rect));
  const rects = done.sort((a, b) => a.y - b.y || a.x - b.x);
  merged.set(path, rects);
  return rects;
}
