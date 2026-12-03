/**
 * Rolling a whole share back to a snapshot (pre-v1 F-10): what nOS will do,
 * taken from its plan, the one consequence to understand, and the result.
 */
import { useQuery } from '@tanstack/react-query'
import { FailedIcon, OfflineIcon, OkIcon, WarningIcon } from '@/components/icons'
import { backupApi } from '@/api/backup'
import type { BackupJob, RestorePlan, RestorePlanRequest, Snapshot } from '@/api/backup.types'
import { formatDateTime } from '@/lib/datetime'
import { andList, inertWhen, serviceName } from './restoreModel'

export type RollbackState =
  | { kind: 'idle' }
  | { kind: 'running' }
  | { kind: 'done'; job: BackupJob }
  | { kind: 'failed'; message: string; safety?: string }

interface WholeShareTabProps {
  snapshot: Snapshot
  shareName: string
  state: RollbackState
  onFilesInstead: () => void
}

export const rollbackRequest = (s: Snapshot): RestorePlanRequest => ({
  source_type: 'local',
  source_id: s.id,
  restore_type: 'full',
  target_path: s.subvolume,
})

/** The plan's steps in words, in its order (stops grouped, starts grouped). */
function steps(plan: RestorePlan, shareName: string): string[] {
  const out: string[] = []
  const stops = plan.actions
    .filter((a) => a.type === 'stop_service')
    .map((a) => serviceName(a.target))
  const starts = plan.actions
    .filter((a) => a.type === 'start_service')
    .map((a) => serviceName(a.target))
  let stopped = false
  let started = false
  for (const a of plan.actions) {
    if (a.type === 'stop_service' && !stopped) {
      out.push(`${andList(stops)} stop while it runs.`)
      stopped = true
    } else if (a.type === 'snapshot') {
      out.push(`nOS keeps ${shareName} as it is now in a safety snapshot.`)
    } else if (a.type === 'rollback') {
      out.push(`The share's content is replaced by the snapshot's.`)
    } else if (a.type === 'start_service' && !started) {
      out.push(`${andList(starts)} start again.`)
      started = true
    }
  }
  return out
}

export function WholeShareTab({ snapshot, shareName, state, onFilesInstead }: WholeShareTabProps) {
  const when = formatDateTime(snapshot.created_at)
  const plan = useQuery({
    queryKey: ['rollback-plan', snapshot.id],
    queryFn: () => backupApi.restore.createPlan(rollbackRequest(snapshot)),
    retry: false,
  })

  if (state.kind === 'done') {
    return (
      <div role="status" className="space-y-2">
        <p className="flex items-center gap-2">
          <OkIcon className="h-4 w-4 text-status-ok" />
          <span>
            The share is back at <span className="font-mono">{when}</span>.
          </span>
        </p>
        {state.job.safety_snapshot && (
          <p>
            The state before the rollback is kept as the snapshot{' '}
            <span className="font-mono">{state.job.safety_snapshot}</span>.
          </p>
        )}
      </div>
    )
  }

  return (
    <div className="space-y-4" {...inertWhen(state.kind === 'running')}>
      <h3 className="font-[560]">
        Roll {shareName} back to <span className="font-mono">{when}</span>
      </h3>
      {plan.isLoading ? (
        <p className="text-sm text-muted-foreground">Checking what a rollback would do.</p>
      ) : plan.isError ? (
        <div role="alert" className="flex items-start justify-between gap-4">
          <div className="flex items-start gap-2">
            <FailedIcon className="mt-0.5 h-4 w-4 shrink-0 text-status-failed" />
            <div>
              <p>nOS could not check what a rollback would do.</p>
              {plan.error instanceof Error && (
                <p className="mt-1 font-mono text-sm text-muted-foreground">{plan.error.message}</p>
              )}
            </div>
          </div>
          <button type="button" className="btn btn-line" onClick={() => plan.refetch()}>
            Try again
          </button>
        </div>
      ) : plan.data && (plan.data.nested?.length ?? 0) > 0 ? (
        <div className="space-y-3">
          <p className="flex items-start gap-2">
            <OfflineIcon className="mt-0.5 h-4 w-4 shrink-0 text-ink-2" />
            <span>
              This share cannot be rolled back as a whole because it holds nested subvolumes.
            </span>
          </p>
          <button type="button" className="btn btn-line" onClick={onFilesInstead}>
            Restore files and folders instead
          </button>
        </div>
      ) : plan.data ? (
        <div className="space-y-3">
          <ol className="list-decimal space-y-1 pl-5">
            {steps(plan.data, shareName).map((s) => (
              <li key={s}>{s}</li>
            ))}
          </ol>
          <p className="flex items-start gap-2">
            <WarningIcon className="mt-0.5 h-4 w-4 shrink-0 text-status-warning" />
            <span>
              Files made or changed since <span className="font-mono">{when}</span> will be gone
              from the share. They stay in the safety snapshot.
            </span>
          </p>
        </div>
      ) : null}
      {state.kind === 'failed' && (
        <div role="alert" className="flex items-start gap-2 border border-status-failed p-3">
          <FailedIcon className="mt-0.5 h-4 w-4 shrink-0 text-status-failed" />
          <div className="text-sm">
            <p>The share was not rolled back.</p>
            {state.message && (
              <p className="mt-1 font-mono text-muted-foreground">{state.message}</p>
            )}
            {state.safety && (
              <p className="mt-1">
                The safety snapshot <span className="font-mono">{state.safety}</span> was taken
                first.
              </p>
            )}
          </div>
        </div>
      )}
    </div>
  )
}

/** Whether the plan allows a rollback (no nested subvolumes); undefined while unknown. */
export function useRollbackAllowed(snapshot: Snapshot): boolean | undefined {
  const plan = useQuery({
    queryKey: ['rollback-plan', snapshot.id],
    queryFn: () => backupApi.restore.createPlan(rollbackRequest(snapshot)),
    retry: false,
  })
  if (!plan.data) return undefined
  return (plan.data.nested?.length ?? 0) === 0
}

/** The tick box the rollback waits for. */
export function UnderstandBox({
  checked,
  onChange,
  disabled,
}: {
  checked: boolean
  onChange: (v: boolean) => void
  disabled: boolean
}) {
  return (
    <label className="flex items-center gap-2 text-sm">
      <input
        type="checkbox"
        className="h-4 w-4"
        checked={checked}
        disabled={disabled}
        onChange={(e) => onChange(e.target.checked)}
      />
      I understand that files made since then leave the share.
    </label>
  )
}
