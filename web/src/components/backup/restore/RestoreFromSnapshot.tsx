/**
 * Restore from snapshot (pre-v1 F-10): two tabs, "Files and folders" (the
 * safe one, open by default: into a new folder, nothing overwritten) and
 * "Whole share" (a rollback, one deliberate step away). Each has its own
 * button; picks survive a change of tab.
 */
import { useState } from 'react'
import { useQueryClient } from '@tanstack/react-query'
import { CopyIcon, FailedIcon, OkIcon, RollBackIcon } from '@/components/icons'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { backupApi } from '@/api/backup'
import type { Snapshot } from '@/api/backup.types'
import { formatDateTime } from '@/lib/datetime'
import { getErrorMessage } from '@/lib/nos-client'
import { FilesTab, FolderName } from './FilesTab'
import {
  UnderstandBox,
  WholeShareTab,
  rollbackRequest,
  useRollbackAllowed,
  type RollbackState,
} from './WholeShareTab'

type FilesState =
  | { kind: 'idle' }
  | { kind: 'running' }
  | { kind: 'done'; folder: string; count: number }
  | { kind: 'failed'; message: string }

interface Props {
  snapshot: Snapshot
  shareName: string
  onClose: () => void
}

const sleep = (ms: number) => new Promise((r) => setTimeout(r, ms))

export function RestoreFromSnapshot({ snapshot, shareName, onClose }: Props) {
  const qc = useQueryClient()
  const [tab, setTab] = useState<'files' | 'share'>('files')
  const [picks, setPicks] = useState<Set<string>>(new Set())
  const [files, setFiles] = useState<FilesState>({ kind: 'idle' })
  const [rollback, setRollback] = useState<RollbackState>({ kind: 'idle' })
  const [understood, setUnderstood] = useState(false)
  const allowed = useRollbackAllowed(snapshot)
  const busy = files.kind === 'running' || rollback.kind === 'running'
  const when = formatDateTime(snapshot.created_at)

  const restoreFiles = async () => {
    if (picks.size === 0) return
    setFiles({ kind: 'running' })
    try {
      const r = await backupApi.snapshots.restoreFiles(snapshot.id, [...picks])
      setFiles({ kind: 'done', folder: r.folder, count: r.restored })
    } catch (e) {
      setFiles({ kind: 'failed', message: getErrorMessage(e) })
    }
  }

  const rollBack = async () => {
    if (!understood || !allowed) return
    setRollback({ kind: 'running' })
    try {
      let job = await backupApi.restore.apply(rollbackRequest(snapshot))
      while (job.state === 'pending' || job.state === 'running') {
        await sleep(1500)
        job = await backupApi.jobs.get(job.id)
      }
      if (job.state === 'succeeded') {
        setRollback({ kind: 'done', job })
      } else {
        setRollback({ kind: 'failed', message: job.error ?? '', safety: job.safety_snapshot })
      }
    } catch (e) {
      setRollback({ kind: 'failed', message: getErrorMessage(e) })
    }
  }

  const close = () => {
    if (busy) return
    if (files.kind === 'done' || rollback.kind === 'done') {
      qc.invalidateQueries({ queryKey: ['snapshots'] })
      qc.invalidateQueries({ queryKey: ['snapshot-stats'] })
    }
    onClose()
  }

  const filesDone = files.kind === 'done'
  const rollbackDone = rollback.kind === 'done'
  const n = picks.size

  return (
    <Dialog open onOpenChange={(open) => !open && close()}>
      <DialogContent
        className="max-w-[720px] [&>*]:min-w-0"
        tabIndex={-1}
        onOpenAutoFocus={(e) => {
          e.preventDefault()
          ;(e.currentTarget as HTMLElement | null)?.focus()
        }}
        onEscapeKeyDown={(e) => busy && e.preventDefault()}
        onPointerDownOutside={(e) => busy && e.preventDefault()}
        onInteractOutside={(e) => busy && e.preventDefault()}
      >
        <DialogHeader>
          <DialogTitle>Restore from snapshot</DialogTitle>
          <DialogDescription>
            {shareName}, snapshot of <span className="font-mono">{when}</span>
          </DialogDescription>
        </DialogHeader>

        {filesDone && files.kind === 'done' ? (
          <FilesResult folder={files.folder} count={files.count} />
        ) : rollbackDone ? (
          <WholeShareTab
            snapshot={snapshot}
            shareName={shareName}
            state={rollback}
            onFilesInstead={() => setTab('files')}
          />
        ) : (
          <Tabs
            value={tab}
            onValueChange={(v) => !busy && setTab(v as 'files' | 'share')}
            className="space-y-4"
          >
            <TabsList>
              <TabsTrigger value="files" disabled={busy && tab !== 'files'}>
                Files and folders
              </TabsTrigger>
              <TabsTrigger value="share" disabled={busy && tab !== 'share'}>
                Whole share
              </TabsTrigger>
            </TabsList>
            <TabsContent value="files">
              <FilesTab
                snapshot={snapshot}
                shareName={shareName}
                picks={picks}
                setPicks={setPicks}
                busy={busy}
              />
              {files.kind === 'failed' && (
                <div
                  role="alert"
                  className="mt-3 flex items-start gap-2 border border-status-failed p-3 text-sm"
                >
                  <FailedIcon className="mt-0.5 h-4 w-4 shrink-0 text-status-failed" />
                  <div>
                    <p>Nothing was restored.</p>
                    {files.message && (
                      <p className="mt-1 font-mono text-muted-foreground">{files.message}</p>
                    )}
                  </div>
                </div>
              )}
            </TabsContent>
            <TabsContent value="share">
              <WholeShareTab
                snapshot={snapshot}
                shareName={shareName}
                state={rollback}
                onFilesInstead={() => setTab('files')}
              />
              {allowed && !rollbackDone && (
                <div className="mt-4">
                  <UnderstandBox checked={understood} onChange={setUnderstood} disabled={busy} />
                </div>
              )}
            </TabsContent>
          </Tabs>
        )}

        <DialogFooter>
          {filesDone ? (
            <>
              <button
                type="button"
                className="btn btn-line"
                onClick={() => {
                  setPicks(new Set())
                  setFiles({ kind: 'idle' })
                }}
              >
                Restore more
              </button>
              <button type="button" className="btn btn-primary" onClick={close}>
                Done
              </button>
            </>
          ) : tab === 'share' && rollbackDone ? (
            <button type="button" className="btn btn-primary" onClick={close}>
              Done
            </button>
          ) : (
            <>
              <button type="button" className="btn" onClick={close} disabled={busy}>
                Cancel
              </button>
              {tab === 'files' ? (
                <button
                  type="button"
                  className="btn btn-primary"
                  aria-disabled={n === 0 || busy}
                  onClick={() => !busy && restoreFiles()}
                >
                  {files.kind === 'running'
                    ? 'Restoring'
                    : files.kind === 'failed'
                      ? 'Try again'
                      : n === 0
                        ? 'Restore'
                        : `Restore ${n} ${n === 1 ? 'item' : 'items'}`}
                </button>
              ) : allowed ? (
                <button
                  type="button"
                  className="btn btn-primary"
                  aria-disabled={!understood || busy}
                  onClick={() => !busy && rollBack()}
                >
                  <RollBackIcon className="h-4 w-4" />
                  {rollback.kind === 'running'
                    ? 'Rolling back'
                    : rollback.kind === 'failed'
                      ? 'Try again'
                      : 'Roll the share back'}
                </button>
              ) : null}
            </>
          )}
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}

function FilesResult({ folder, count }: { folder: string; count: number }) {
  const [copied, setCopied] = useState(false)
  return (
    <div role="status" className="space-y-3">
      <p className="flex items-center gap-2">
        <OkIcon className="h-4 w-4 text-status-ok" />
        <span>
          Restored {count} {count === 1 ? 'item' : 'items'}.
        </span>
      </p>
      <p>They are in a new folder at the top of the share:</p>
      <div className="flex flex-wrap items-center gap-2">
        <FolderName name={folder} />
        <button
          type="button"
          className="btn btn-line"
          onClick={() =>
            navigator.clipboard?.writeText(folder).then(
              () => setCopied(true),
              () => {},
            )
          }
        >
          <CopyIcon className="mr-1 h-4 w-4" />
          {copied ? 'Copied' : 'Copy'}
        </button>
      </div>
      <p className="text-muted-foreground">
        Nothing in the share was changed. The folder stays until you delete it.
      </p>
    </div>
  )
}
