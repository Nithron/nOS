import { describe, expect, it } from 'vitest'
import {
  addPick,
  andList,
  coveringPick,
  removePick,
  restoreFolderName,
  sortEntries,
} from './restoreModel'

const e = (name: string, dir = false) => ({ name, dir, size: 1, mtime: '2026-12-03T18:00:00Z' })

describe('restoring from a snapshot (pre-v1 F-10)', () => {
  it('lists folders first, then names with numbers in order', () => {
    const got = sortEntries([
      e('b.txt'),
      e('Photos', true),
      e('file10.txt'),
      e('.hidden'),
      e('file2.txt'),
      e('apps', true),
    ]).map((x) => x.name)
    expect(got).toEqual(['apps', 'Photos', '.hidden', 'b.txt', 'file2.txt', 'file10.txt'])
  })

  it('picks a folder in place of the picks inside it', () => {
    let p = addPick(new Set(), 'Photos/2026/a.jpg')
    p = addPick(p, 'notes.txt')
    p = addPick(p, 'Photos')
    expect([...p].sort()).toEqual(['Photos', 'notes.txt'])
    expect(coveringPick(p, 'Photos/2026')).toBe('Photos')
    expect(coveringPick(p, 'Photosynthesis')).toBeUndefined()
    expect([...removePick(p, 'Photos')]).toEqual(['notes.txt'])
  })

  it('names the new folder as nos-agent does', () => {
    expect(restoreFolderName('/srv/pool/family/.snapshots/20261203-180000-manual')).toBe(
      'Restored from snapshot 2026-12-03 18-00-00 UTC',
    )
  })

  it('joins words', () => {
    expect(andList(['Samba'])).toBe('Samba')
    expect(andList(['Samba', 'NFS'])).toBe('Samba and NFS')
    expect(andList(['Samba', 'NFS', 'the apps'])).toBe('Samba, NFS and the apps')
  })
})
