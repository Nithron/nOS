/**
 * The snapshots on each destination (pre-v1 F-10, part b): asked there now,
 * each destination on its own; one not here can be brought back as a local
 * snapshot, and one here too opens the restore dialog.
 */
import { useState } from 'react'
import { Link } from 'react-router-dom'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { FailedIcon, OkIcon } from '@/components/icons'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { backupApi } from '@/api/backup'
import type { Destination, DestinationSnapshot, Snapshot } from '@/api/backup.types'
import { formatDateTime } from '@/lib/datetime'
import { getErrorMessage } from '@/lib/nos-client'
import { RestoreFromSnapshot } from './restore/RestoreFromSnapshot'

type RowState =
  | { kind: 'bringing'; progress?: number }
  | { kind: 'done'; localId: string }
  | { kind: 'failed'; message: string }

const sleep = (ms: number) => new Promise((r) => setTimeout(r, ms))
const PER_SHARE = 5

/** The local snapshot the restore dialog opens. */
const localSnapshot = (s: DestinationSnapshot, id: string): Snapshot => ({
  id,
  subvolume: s.subvolume ?? '',
  path: `${s.subvolume}/.snapshots/${s.name}`,
  created_at: s.time,
  read_only: true,
})

export function DestinationSnapshots({ dest }: { dest: Destination }) {
  const qc = useQueryClient()
  const q = useQuery({
    queryKey: ['dest-snapshots', dest.id],
    queryFn: () => backupApi.destinations.snapshots(dest.id),
    retry: false,
  })
  const [rows, setRows] = useState<Record<string, RowState>>({})
  const [confirm, setConfirm] = useState<DestinationSnapshot | null>(null)
  const [restore, setRestore] = useState<{ snap: Snapshot; share: string } | null>(null)
  const [all, setAll] = useState<Record<string, boolean>>({})
  const key = (s: DestinationSnapshot) => `${s.share}/${s.name}`

  const bringBack = async (s: DestinationSnapshot) => {
    setConfirm(null)
    setRows((r) => ({ ...r, [key(s)]: { kind: 'bringing' } }))
    try {
      let job = await backupApi.restore.fetch({
        destination_id: dest.id,
        share: s.share,
        name: s.name,
        subvolume: s.subvolume!,
      })
      while (job.state === 'pending' || job.state === 'running') {
        setRows((r) => ({
          ...r,
          [key(s)]: {
            kind: 'bringing',
            progress: job.progress > 0 && job.progress < 100 ? job.progress : undefined,
          },
        }))
        await sleep(2000)
        job = await backupApi.jobs.get(job.id)
      }
      if (job.state === 'succeeded' && job.snapshot_id) {
        setRows((r) => ({ ...r, [key(s)]: { kind: 'done', localId: job.snapshot_id! } }))
        qc.invalidateQueries({ queryKey: ['snapshots'] })
      } else {
        setRows((r) => ({ ...r, [key(s)]: { kind: 'failed', message: job.error ?? '' } }))
      }
    } catch (e) {
      setRows((r) => ({ ...r, [key(s)]: { kind: 'failed', message: getErrorMessage(e) } }))
    }
  }

  const list = q.data?.snapshots ?? []
  const groups = new Map<string, DestinationSnapshot[]>()
  for (const s of list) groups.set(s.share, [...(groups.get(s.share) ?? []), s])
  const shareLabel = (g: DestinationSnapshot[]) => g[0].share_name ?? g[0].share
  const ordered = [...groups.values()].sort((a, b) => shareLabel(a).localeCompare(shareLabel(b)))
  for (const g of ordered) g.sort((a, b) => b.time.localeCompare(a.time))

  return (
    <section className="space-y-3" aria-labelledby={`snaps-${dest.id}`}>
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h3 id={`snaps-${dest.id}`} className="font-[560]">
          {dest.name}
        </h3>
        <div className="flex items-center gap-3 text-sm">
          {q.data && list.length > 0 && (
            <span aria-live="polite">
              {list.length} in {groups.size} {groups.size === 1 ? 'share' : 'shares'}
              <span className="ml-2 font-mono text-muted-foreground">
                as of {formatDateTime(q.data.as_of)}
              </span>
            </span>
          )}
          {q.data && list.length === 0 && (
            <span className="font-mono text-muted-foreground">as of {formatDateTime(q.data.as_of)}</span>
          )}
          <Button variant="ghost" size="sm" onClick={() => q.refetch()} disabled={q.isFetching}>
            Read again
          </Button>
        </div>
      </div>

      {q.isError && !q.data ? (
        <div role="alert" className="flex items-start justify-between gap-4">
          <div className="flex items-start gap-2">
            <FailedIcon className="mt-0.5 h-4 w-4 shrink-0 text-status-failed" />
            <div>
              <p>{dest.name} could not be reached.</p>
              <p className="mt-1 font-mono text-sm text-muted-foreground">
                {getErrorMessage(q.error)}
              </p>
            </div>
          </div>
          <Button variant="outline" size="sm" onClick={() => q.refetch()}>
            Try again
          </Button>
        </div>
      ) : !q.data ? (
        <p className="text-sm text-muted-foreground">Asking {dest.name} for its snapshots.</p>
      ) : list.length === 0 ? (
        <p className="text-sm text-muted-foreground">
          Nothing has been sent there yet. A schedule sends its snapshots there once this
          destination is chosen in{' '}
          <Link
            to="/backup/schedules"
            className="underline decoration-ink-2 underline-offset-4 hover:decoration-ink"
          >
            Backup &gt; Schedules
          </Link>
          .
        </p>
      ) : (
        <div className={`space-y-4 ${q.isFetching ? 'opacity-50' : ''}`} aria-busy={q.isFetching}>
          {ordered.map((g) => {
            const here = !!g[0].subvolume
            const shown = all[g[0].share] ? g : g.slice(0, PER_SHARE)
            return (
              <div key={g[0].share}>
                <p className="text-sm font-medium">
                  {here ? shareLabel(g) : `${g[0].share}, not on this NAS`}
                </p>
                {!here && (
                  <p className="text-sm text-muted-foreground">
                    This share does not exist here, so its snapshots cannot be brought back.
                  </p>
                )}
                <ul
                  className="mt-1 divide-y divide-hairline border-y border-hairline"
                  aria-live="polite"
                >
                  {shown.map((s) => {
                    const st = rows[key(s)]
                    const localId = st?.kind === 'done' ? st.localId : s.local_id
                    const restoreBtn = localId && (
                      <Button
                        variant="ghost"
                        size="sm"
                        onClick={() =>
                          setRestore({ snap: localSnapshot(s, localId), share: shareLabel(g) })
                        }
                      >
                        Restore from it
                      </Button>
                    )
                    return (
                      <li
                        key={s.name}
                        className="flex flex-wrap items-center justify-between gap-x-4 gap-y-1 py-1.5"
                      >
                        <span className="font-mono text-sm tabular-nums">
                          {formatDateTime(s.time)}
                        </span>
                        <span className="flex flex-wrap items-center justify-end gap-2 text-sm">
                          {!here ? null : st?.kind === 'bringing' ? (
                            <span>
                              Bringing back
                              {st.progress !== undefined && (
                                <span className="ml-2 font-mono">{st.progress} %</span>
                              )}
                            </span>
                          ) : st?.kind === 'done' ? (
                            <>
                              <span className="inline-flex items-center gap-2">
                                <OkIcon className="h-4 w-4 text-status-ok" />
                                Now a local snapshot of {shareLabel(g)}
                              </span>
                              {restoreBtn}
                            </>
                          ) : st?.kind === 'failed' ? (
                            <span className="flex w-full flex-wrap items-center justify-end gap-2">
                              <span className="inline-flex items-center gap-2">
                                <FailedIcon className="h-4 w-4 text-status-failed" />
                                Not brought back
                              </span>
                              <Button variant="outline" size="sm" onClick={() => setConfirm(s)}>
                                Try again
                              </Button>
                              {st.message && (
                                <span className="w-full text-right font-mono text-muted-foreground">
                                  {st.message}
                                </span>
                              )}
                            </span>
                          ) : localId ? (
                            <>
                              <span className="text-muted-foreground">Here too</span>
                              {restoreBtn}
                            </>
                          ) : (
                            <Button variant="outline" size="sm" onClick={() => setConfirm(s)}>
                              Bring back
                            </Button>
                          )}
                        </span>
                      </li>
                    )
                  })}
                </ul>
                {g.length > PER_SHARE && !all[g[0].share] && (
                  <Button
                    variant="ghost"
                    size="sm"
                    className="mt-1"
                    onClick={() => setAll((a) => ({ ...a, [g[0].share]: true }))}
                  >
                    Show all {g.length}
                  </Button>
                )}
              </div>
            )
          })}
        </div>
      )}

      <Dialog open={!!confirm} onOpenChange={(o) => !o && setConfirm(null)}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>Bring a snapshot back</DialogTitle>
            <DialogDescription>
              {confirm && (
                <>
                  nOS receives {confirm.share_name ?? confirm.share}, snapshot of{' '}
                  <span className="font-mono">{formatDateTime(confirm.time)}</span>, from{' '}
                  {dest.name} and keeps it as a local snapshot of{' '}
                  {confirm.share_name ?? confirm.share}. Nothing in the share changes. It can take a
                  few minutes.
                </>
              )}
            </DialogDescription>
          </DialogHeader>
          <DialogFooter>
            <button type="button" className="btn" onClick={() => setConfirm(null)}>
              Cancel
            </button>
            <button
              type="button"
              className="btn btn-primary"
              onClick={() => confirm && bringBack(confirm)}
            >
              Bring back
            </button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
      {restore && (
        <RestoreFromSnapshot
          snapshot={restore.snap}
          shareName={restore.share}
          onClose={() => setRestore(null)}
        />
      )}
    </section>
  )
}
