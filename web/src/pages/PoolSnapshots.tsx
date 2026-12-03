/**
 * A pool's snapshots: the backup snapshots of subvolumes in this pool, and
 * a snapshot taken of one of them. (pre-v1 #97: it listed from GET
 * /v1/pools/{id}/snapshots, which nosd doesn't serve, so the list was always
 * empty; and it took snapshots past the backup list, which never showed
 * them.)
 */
import { useState } from 'react'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { backupApi } from '@/api/backup'
import { getErrorMessage } from '@/lib/nos-client'
import { FailedIcon } from '@/components/icons'
import { toast } from '@/components/ui/toast'

export function PoolSnapshots({ mount }: { mount?: string }) {
  const qc = useQueryClient()
  const [name, setName] = useState('snap-' + new Date().toISOString().slice(0, 19).replace(/[:T]/g, '-'))
  const [subvol, setSubvol] = useState('')
  const [error, setError] = useState<string | null>(null)
  const [creating, setCreating] = useState(false)

  const { data, isLoading, error: loadError } = useQuery({
    queryKey: ['backup', 'snapshots'],
    queryFn: () => backupApi.snapshots.list(),
    enabled: !!mount,
  })
  const inPool = (p: string) => !!mount && (p === mount || p.startsWith(mount + '/'))
  const snaps = (data?.snapshots ?? []).filter((s) => inPool(s.subvolume))

  async function createSnap() {
    setError(null)
    const target = subvol.trim() || (mount ? `${mount}/data` : '')
    if (!inPool(target)) {
      setError(`The subvolume must be in this pool (${mount ?? 'its mount point'}).`)
      return
    }
    setCreating(true)
    try {
      await backupApi.snapshots.create({ subvolumes: [target], tag: name || undefined })
      toast.success('Snapshot started')
      setTimeout(() => qc.invalidateQueries({ queryKey: ['backup', 'snapshots'] }), 1500)
    } catch (e) {
      setError(getErrorMessage(e))
    } finally {
      setCreating(false)
    }
  }

  if (!mount) return <p className="text-sm text-ink-2">The pool isn&apos;t mounted, so it has no snapshots to show.</p>

  return (
    <div className="space-y-3">
      <div className="space-y-2">
        <div className="flex flex-wrap items-end gap-3">
          <label className="min-w-0 flex-1 basis-64">
            <span className="mb-1 block text-sm font-medium">Subvolume path</span>
            <input className="field font-mono" placeholder={`${mount}/data`} value={subvol} onChange={(e) => setSubvol(e.target.value)} />
          </label>
          <label className="min-w-0 flex-1 basis-48">
            <span className="mb-1 block text-sm font-medium">Name</span>
            <input className="field font-mono" value={name} onChange={(e) => setName(e.target.value)} />
          </label>
          <button className="btn btn-primary" onClick={createSnap} disabled={creating}>
            {creating ? 'Starting' : 'Create snapshot'}
          </button>
        </div>
        {error && (
          <p role="alert" className="flex items-start gap-2 text-sm">
            <FailedIcon className="mt-0.5 h-4 w-4 shrink-0 text-status-failed" />
            {error}
          </p>
        )}
      </div>
      {isLoading ? (
        <p className="text-sm text-ink-2">Loading the snapshots</p>
      ) : loadError ? (
        <p role="alert" className="flex items-start gap-2 text-sm">
          <FailedIcon className="mt-0.5 h-4 w-4 shrink-0 text-status-failed" />
          Could not load the snapshots: {getErrorMessage(loadError)}
        </p>
      ) : snaps.length === 0 ? (
        <p className="text-sm text-ink-2">No snapshots of this pool&apos;s subvolumes yet.</p>
      ) : (
        <>
          {/* Narrow: one column, the path under the name (the picker's pattern). */}
          <ul className="divide-y divide-hairline border-y border-hairline sm:hidden">
            {snaps.map((s) => (
              <li key={s.id} className="py-3">
                <span className="block break-all font-mono text-sm">{s.agent_id || s.id}</span>
                <span className="mt-1 block break-all font-mono text-xs text-ink-2">{s.path}</span>
              </li>
            ))}
          </ul>
          <table className="hidden w-full text-sm sm:table">
            <thead className="text-left font-mono text-[0.8125rem] text-ink-2">
              <tr className="border-b border-hairline"><th className="py-2 font-normal">Name</th><th className="py-2 font-normal">Path</th></tr>
            </thead>
            <tbody>
              {snaps.map((s) => (
                <tr key={s.id} className="border-b border-hairline">
                  <td className="py-3 pr-4 font-mono">{s.agent_id || s.id}</td>
                  <td className="break-all font-mono text-xs">{s.path}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </>
      )}
    </div>
  )
}
