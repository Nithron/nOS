/**
 * The folder tree's choices (pre-v1 F-13): which folders of a share sync.
 * A folder is ticked when chosen or inside a chosen one, partly chosen when
 * a folder inside it is chosen. Paths are share-relative, with "/".
 */
export type TickState = 'ticked' | 'mixed' | 'empty';

const under = (p: string, dir: string) => p.startsWith(dir + '/');

export function tickState(chosen: readonly string[], path: string): TickState {
  if (chosen.some((c) => c === path || under(path, c))) return 'ticked';
  if (chosen.some((c) => under(c, path))) return 'mixed';
  return 'empty';
}

/**
 * Ticks or unticks a folder. Unticking one inside a chosen folder chooses
 * that folder's other children instead, level by level down to it (their
 * lists are known: the user opened them to get there).
 */
export function toggle(chosen: readonly string[], path: string, childrenOf: (dir: string) => string[] | undefined): string[] {
  const state = tickState(chosen, path);
  if (state !== 'ticked') {
    return [...chosen.filter((c) => !under(c, path)), path].sort();
  }
  const owner = chosen.find((c) => c === path || under(path, c));
  let next = chosen.filter((c) => c !== owner);
  if (owner && owner !== path) {
    let dir = owner;
    while (dir !== path) {
      const kids = childrenOf(dir) ?? [];
      const onPath = kids.find((k) => k === path || under(path, k));
      next = [...next, ...kids.filter((k) => k !== onPath)];
      if (!onPath) break;
      dir = onPath;
    }
  }
  return next.sort();
}

export function chosenLabel(n: number): string {
  return n === 1 ? '1 folder chosen' : `${n} folders chosen`;
}
