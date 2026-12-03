/**
 * Picks and names for restoring from a snapshot (pre-v1 F-10).
 */
import type { SnapshotEntry } from '@/api/backup.types'

/** Folders first, then names A to Z with numbers in order. */
export function sortEntries(entries: SnapshotEntry[]): SnapshotEntry[] {
  const collator = new Intl.Collator(undefined, { numeric: true, sensitivity: 'base' })
  return [...entries].sort((a, b) =>
    a.dir !== b.dir ? (a.dir ? -1 : 1) : collator.compare(a.name, b.name),
  )
}

export const joinPath = (folder: string[], name: string) => [...folder, name].join('/')

/** The picked folder that holds path (path itself included), if any. */
export function coveringPick(picks: ReadonlySet<string>, path: string): string | undefined {
  const parts = path.split('/')
  for (let i = 1; i <= parts.length; i++) {
    const p = parts.slice(0, i).join('/')
    if (picks.has(p)) return p
  }
  return undefined
}

/** Picks path; a folder's own picks inside it go (the folder holds them). */
export function addPick(picks: ReadonlySet<string>, path: string): Set<string> {
  const next = new Set<string>()
  for (const p of picks) if (!p.startsWith(path + '/')) next.add(p)
  next.add(path)
  return next
}

export function removePick(picks: ReadonlySet<string>, path: string): Set<string> {
  const next = new Set(picks)
  next.delete(path)
  return next
}

/** "Restored from snapshot 2026-12-03 18-00-00 UTC" (snapshot names are in UTC) for .../.snapshots/20261203-180000-manual (as nos-agent names it). */
export function restoreFolderName(snapshotPath: string): string {
  const base = snapshotPath.split('/').pop() ?? ''
  const m = /^(\d{4})(\d{2})(\d{2})-(\d{2})(\d{2})(\d{2})/.exec(base)
  return m
    ? `Restored from snapshot ${m[1]}-${m[2]}-${m[3]} ${m[4]}-${m[5]}-${m[6]} UTC`
    : `Restored from snapshot ${base}`
}

/** The words for a service a rollback stops. */
const serviceNames: Record<string, string> = {
  smbd: 'Samba',
  'nfs-server': 'NFS',
  docker: 'the apps',
}
export const serviceName = (s: string) => serviceNames[s] ?? s

/** "Samba and NFS", "Samba, NFS and the apps". */
export function andList(items: string[]): string {
  if (items.length <= 1) return items.join('')
  return `${items.slice(0, -1).join(', ')} and ${items[items.length - 1]}`
}

/** The inert attribute (React 18's types don't know it yet). */
export const inertWhen = (on: boolean): Record<string, string> => (on ? { inert: '' } : {})
