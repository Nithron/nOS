import { useState } from 'react'
import { formatDate, formatDateTime } from '@/lib/datetime'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import {
  AddIcon,
  CloseIcon,
  ConnectionIcon,
  DeleteIcon,
  KeyIcon,
  SendTestIcon,
} from '@/components/icons'
import { PageHeader } from '@/components/ui/page-header'
import { Card } from '@/components/ui/card-enhanced'
import { Button } from '@/components/ui/button'
import { Mark, Meter, StatusMark, type MarkState } from '@/components/ui/pixel'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import { toast } from '@/components/ui/toast'
import { getErrorMessage } from '@/lib/nos-client'
import { backupApi } from '@/api/backup'
import { DestinationSnapshots } from '@/components/backup/DestinationSnapshots'
import { AddDestinationDialog } from '@/components/backup/destinations/AddDestinationDialog'
import { cloudWhere, recoveryUnconfirmed } from '@/components/backup/destinations/cloudModel'
import type { BackupJob, Destination, JobState } from '@/api/backup.types'

const keys = {
  destinations: ['backup', 'destinations'] as const,
  jobs: ['backup', 'jobs'] as const,
  snapshots: ['backup', 'snapshots'] as const,
}

function target(d: Destination): string {
  if (d.type === 'rclone') return cloudWhere(d).where
  if (d.type === 'ssh')
    return `${d.user}@${d.host}${d.port && d.port !== 22 ? `:${d.port}` : ''}:${d.path}`
  return d.path ?? ''
}

// A job's state as a mark: pending is a warning (it waits), running a
// lamp, succeeded in order, failed a cross, canceled off.
const stateMark: Record<JobState, MarkState> = {
  pending: 'warning',
  running: 'running',
  succeeded: 'ok',
  failed: 'failed',
  canceled: 'off',
}

function SSHKeyDialog({ dest, onClose }: { dest: Destination | null; onClose: () => void }) {
  const [key, setKey] = useState('')
  const save = useMutation({
    mutationFn: () => backupApi.destinations.storeSSHKey(dest!.id, { key: key.trim() + '\n' }),
    onSuccess: () => {
      toast.success('Key saved')
      setKey('')
      onClose()
    },
    onError: (e) => toast.error(getErrorMessage(e)),
  })
  return (
    <Dialog open={dest !== null} onOpenChange={(o) => !o && onClose()}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>Replace the key for {dest?.name}</DialogTitle>
          <DialogDescription>
            The private key nOS signs in to {dest ? target(dest) : ''} with.
          </DialogDescription>
        </DialogHeader>
        <textarea
          aria-label="Private key"
          className="h-32 w-full rounded-md border border-input bg-background p-2 font-mono text-xs"
          value={key}
          onChange={(e) => setKey(e.target.value)}
          spellCheck={false}
        />
        <DialogFooter>
          <Button variant="outline" onClick={onClose}>
            Cancel
          </Button>
          <Button onClick={() => save.mutate()} disabled={!key.trim() || save.isPending}>
            Save key
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}

function CopyNowDialog({ dest, onClose }: { dest: Destination | null; onClose: () => void }) {
  const qc = useQueryClient()
  const snapshots = useQuery({
    queryKey: keys.snapshots,
    queryFn: () => backupApi.snapshots.list(),
    enabled: dest !== null,
  })
  const [snapshotId, setSnapshotId] = useState('')
  const list = (snapshots.data?.snapshots ?? [])
    .slice()
    .sort((a, b) => b.created_at.localeCompare(a.created_at))
  const replicate = useMutation({
    mutationFn: () => backupApi.replicate({ destination_id: dest!.id, snapshot_id: snapshotId }),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: keys.jobs })
      toast.success('Copy started')
      setSnapshotId('')
      onClose()
    },
    onError: (e) => toast.error(getErrorMessage(e)),
  })
  return (
    <Dialog open={dest !== null} onOpenChange={(o) => !o && onClose()}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>Copy a snapshot to {dest?.name}</DialogTitle>
          <DialogDescription>
            The copy runs in the background; its progress is listed below.
          </DialogDescription>
        </DialogHeader>
        {snapshots.isLoading && <p className="text-sm text-muted-foreground">Loading snapshots…</p>}
        {snapshots.error && (
          <p className="text-sm text-destructive">{getErrorMessage(snapshots.error)}</p>
        )}
        {!snapshots.isLoading && list.length === 0 && (
          <p className="text-sm text-muted-foreground">
            There are no snapshots yet. Take one under Backup › Snapshots.
          </p>
        )}
        {list.length > 0 && (
          <select
            aria-label="Snapshot"
            className="h-10 w-full rounded-md border border-input bg-background px-3 text-sm"
            value={snapshotId}
            onChange={(e) => setSnapshotId(e.target.value)}
          >
            <option value="">Choose a snapshot</option>
            {list.map((s) => (
              <option key={s.id} value={s.id}>
                {s.subvolume} · {formatDateTime(s.created_at)}
              </option>
            ))}
          </select>
        )}
        <DialogFooter>
          <Button variant="outline" onClick={onClose}>
            Cancel
          </Button>
          <Button onClick={() => replicate.mutate()} disabled={!snapshotId || replicate.isPending}>
            <SendTestIcon className="mr-2 h-4 w-4" aria-hidden />
            Copy
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}

/** Where copies go, without any secret; for a cloud one, what they are. */
function Where({ d }: { d: Destination }) {
  if (d.type !== 'rclone') return <p className="break-all font-mono text-xs">{target(d)}</p>
  const { where, provider } = cloudWhere(d)
  return (
    <div className="space-y-1">
      <p className="text-xs">
        <span className="break-all font-mono">{where}</span>
        {provider && <span className="text-muted-foreground"> {provider}</span>}
      </p>
      <p className="text-xs text-muted-foreground">
        Encrypted files.
        {d.recovery_given_at && <> Recovery text given on {formatDate(d.recovery_given_at)}.</>}
      </p>
      {recoveryUnconfirmed(d) && (
        <p className="flex items-start gap-2 text-xs">
          <Mark state="warning" className="mt-px shrink-0" />
          <span>
            Recovery text not confirmed as saved. Remove this destination and add it again to get a
            new one.
          </span>
        </p>
      )}
    </div>
  )
}

function DestinationsCard() {
  const qc = useQueryClient()
  const { data, isLoading, error, refetch } = useQuery({
    queryKey: keys.destinations,
    queryFn: backupApi.destinations.list,
  })
  const [adding, setAdding] = useState(false)
  const [keyFor, setKeyFor] = useState<Destination | null>(null)
  const [copyTo, setCopyTo] = useState<Destination | null>(null)
  const refresh = () => qc.invalidateQueries({ queryKey: keys.destinations })
  const test = useMutation({
    mutationFn: (d: Destination) => backupApi.destinations.test(d.id),
    onSuccess: (r, d) => {
      if (r.success) toast.success(`${d.name} is reachable`)
      else toast.error(`${d.name}: ${r.error ?? 'not reachable'}`)
      refresh()
    },
    onError: (e) => toast.error(getErrorMessage(e)),
  })
  const remove = useMutation({
    mutationFn: (d: Destination) => backupApi.destinations.delete(d.id),
    onSuccess: (_, d) => {
      toast.success(`${d.name} removed; copies already there stay`)
      refresh()
    },
    onError: (e) => toast.error(getErrorMessage(e)),
  })
  const list = data?.destinations ?? []
  const actions = (d: Destination) => (
    <div className="flex flex-wrap justify-end gap-1">
      {!recoveryUnconfirmed(d) && (
        <Button variant="outline" size="sm" onClick={() => setCopyTo(d)}>
          <SendTestIcon className="mr-1 h-4 w-4" aria-hidden />
          Copy now
        </Button>
      )}
      <Button
        variant="ghost"
        size="sm"
        onClick={() => test.mutate(d)}
        disabled={test.isPending}
        title="Check the connection"
      >
        <ConnectionIcon className="h-4 w-4" aria-hidden />
        <span className="sr-only">Check the connection to {d.name}</span>
      </Button>
      {d.type === 'ssh' && (
        <Button variant="ghost" size="sm" onClick={() => setKeyFor(d)} title="Replace the SSH key">
          <KeyIcon className="h-4 w-4" aria-hidden />
          <span className="sr-only">Replace the SSH key of {d.name}</span>
        </Button>
      )}
      <Button
        variant="ghost"
        size="sm"
        onClick={() => remove.mutate(d)}
        disabled={remove.isPending}
        title="Remove"
      >
        <DeleteIcon className="h-4 w-4 text-ink" aria-hidden />
        <span className="sr-only">Remove {d.name}</span>
      </Button>
    </div>
  )

  return (
    <Card
      title="Destinations"
      description="Where snapshots are copied to"
      isLoading={isLoading}
      error={error ? getErrorMessage(error) : null}
      onRetry={() => refetch()}
      actions={
        <Button size="sm" onClick={() => setAdding(true)}>
          <AddIcon className="mr-2 h-4 w-4" aria-hidden />
          Add destination
        </Button>
      }
    >
      {list.length === 0 ? (
        <p className="text-sm text-muted-foreground">
          No destinations yet. Add another machine over SSH, a second disk, or cloud storage, to
          keep copies of your snapshots off this one.
        </p>
      ) : (
        <>
          {/* Under 640 px each destination stacks: name and where, the last check, the actions. */}
          <ul className="divide-y divide-hairline sm:hidden">
            {list.map((d) => (
              <li key={d.id} className="space-y-1 py-3">
                <p className="font-medium">{d.name}</p>
                <Where d={d} />
                <p className="text-sm text-muted-foreground">
                  Last check {d.last_test ? formatDateTime(d.last_test) : 'never'}
                </p>
                {actions(d)}
              </li>
            ))}
          </ul>
          <Table className="hidden sm:table">
            <TableHeader>
              <TableRow>
                <TableHead>Name</TableHead>
                <TableHead>Where</TableHead>
                <TableHead>Last check</TableHead>
                <TableHead className="text-right">Actions</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {list.map((d) => (
                <TableRow key={d.id}>
                  <TableCell className="font-medium">{d.name}</TableCell>
                  <TableCell>
                    <Where d={d} />
                  </TableCell>
                  <TableCell className="text-sm text-muted-foreground">
                    {d.last_test ? formatDateTime(d.last_test) : 'Never'}
                  </TableCell>
                  <TableCell>{actions(d)}</TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        </>
      )}
      <AddDestinationDialog open={adding} onOpenChange={setAdding} />
      <SSHKeyDialog dest={keyFor} onClose={() => setKeyFor(null)} />
      <CopyNowDialog dest={copyTo} onClose={() => setCopyTo(null)} />
    </Card>
  )
}

function CopiesCard() {
  const qc = useQueryClient()
  const destinations = useQuery({
    queryKey: keys.destinations,
    queryFn: backupApi.destinations.list,
  })
  const { data, isLoading, error, refetch } = useQuery({
    queryKey: keys.jobs,
    queryFn: () => backupApi.jobs.list(50),
    // Poll while a copy runs.
    refetchInterval: (q) =>
      (q.state.data?.jobs ?? []).some(
        (j: BackupJob) => j.state === 'running' || j.state === 'pending',
      )
        ? 3000
        : false,
  })
  const cancel = useMutation({
    mutationFn: (id: string) => backupApi.jobs.cancel(id),
    onSuccess: () => qc.invalidateQueries({ queryKey: keys.jobs }),
    onError: (e) => toast.error(getErrorMessage(e)),
  })
  const names = new Map((destinations.data?.destinations ?? []).map((d) => [d.id, d.name]))
  const jobs = (data?.jobs ?? []).filter((j) => j.type === 'replicate')

  return (
    <Card
      title="Recent copies"
      isLoading={isLoading}
      error={error ? getErrorMessage(error) : null}
      onRetry={() => refetch()}
    >
      {jobs.length === 0 ? (
        <p className="text-sm text-muted-foreground">No copies yet.</p>
      ) : (
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead>Started</TableHead>
              <TableHead>To</TableHead>
              <TableHead>State</TableHead>
              <TableHead className="text-right" />
            </TableRow>
          </TableHeader>
          <TableBody>
            {jobs.map((j) => (
              <TableRow key={j.id}>
                <TableCell className="font-mono text-sm">{formatDateTime(j.started_at)}</TableCell>
                <TableCell className="text-sm">
                  {names.get(j.destination_id ?? '') ?? j.destination_id}
                </TableCell>
                <TableCell>
                  <StatusMark state={stateMark[j.state]} className="text-sm">
                    {j.state}
                  </StatusMark>
                  {j.state === 'running' && (
                    <Meter
                      className="mt-1"
                      value={j.progress}
                      kind="progress"
                      blocks={10}
                      label="Copy progress"
                    />
                  )}
                  {j.type === 'replicate' && <SendLine job={j} />}
                  {j.error && <p className="mt-1 text-xs text-status-failed-text">{j.error}</p>}
                </TableCell>
                <TableCell className="text-right">
                  {(j.state === 'running' || j.state === 'pending') && (
                    <Button
                      variant="ghost"
                      size="sm"
                      onClick={() => cancel.mutate(j.id)}
                      disabled={cancel.isPending}
                    >
                      <CloseIcon className="mr-1 h-4 w-4" aria-hidden />
                      Stop
                    </Button>
                  )}
                </TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      )}
    </Card>
  )
}

/**
 * Off-site copies: snapshots sent to another machine, a disk or cloud storage. (This page used
 * to call a remote-backup API that never existed, /remote/destinations and
 * /remote/jobs; it now uses the backup service's destinations and
 * replication.)
 */
/** The snapshots on each destination, each asked on its own (F-10). */
function DestinationSnapshotsCard() {
  const { data } = useQuery({ queryKey: keys.destinations, queryFn: backupApi.destinations.list })
  const list = data?.destinations ?? []
  if (list.length === 0) return null
  return (
    <Card title="Snapshots there" description="What each destination holds, asked there now">
      <div className="space-y-6">
        {list.map((d) => (
          <DestinationSnapshots key={d.id} dest={d} />
        ))}
      </div>
    </Card>
  )
}

/** How a replication sent: only what changed, or whole and why (F-10). */
function SendLine({ job }: { job: BackupJob }) {
  const { data } = useQuery({ queryKey: ['snapshots'], queryFn: () => backupApi.snapshots.list() })
  const base = data?.snapshots.find((s) => s.id === job.base_snapshot)
  const since = base ? formatDateTime(base.created_at) : 'the last copy'
  const done = job.state === 'succeeded'
  const text = job.incremental
    ? `${done ? 'Sent' : 'Sending'} only what changed since ${since}`
    : done
      ? `Sent whole${job.whole_reason ? `: ${job.whole_reason}.` : ''}`
      : 'Sending the whole snapshot'
  return <p className="mt-1 text-xs text-muted-foreground">{text}</p>
}

export function Remote() {
  return (
    <div className="space-y-6">
      <PageHeader
        title="Off-site copies"
        description="Copies of your snapshots on another machine, a disk or cloud storage"
      />
      {/* One ruled group: the two panels share their border. */}
      <div className="[&>*+*]:-mt-px">
        <DestinationsCard />
        <DestinationSnapshotsCard />
        <CopiesCard />
      </div>
    </div>
  )
}
