/**
 * Add a backup destination (pre-v1 F-10): another machine over SSH, a local
 * disk, or cloud storage or a file server through rclone. A cloud one is
 * tested when added and answers its recovery text once, which replaces the
 * form until the user says it is saved.
 */
import { useEffect, useRef, useState, type RefObject } from 'react'
import { useQueryClient } from '@tanstack/react-query'
import { FailedIcon } from '@/components/icons'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import {
  Dialog,
  DialogContent,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { toast } from '@/components/ui/toast'
import { backupApi } from '@/api/backup'
import type { CreateDestinationRequest } from '@/api/backup.types'
import { getErrorMessage } from '@/lib/nos-client'
import { inertWhen } from '../restore/restoreModel'
import { CloudFields } from './CloudFields'
import { RecoveryStep } from './RecoveryStep'
import {
  cloudRequest,
  failureLine,
  initialValues,
  problems,
  type Service,
  type Values,
} from './cloudModel'

// The backend's rules (pkg/backup/replication.go).
const HOST_PATTERN = /^[A-Za-z0-9][A-Za-z0-9.:-]{0,252}$/
const USER_PATTERN = /^[a-z_][a-z0-9_-]{0,31}$/
const PATH_PATTERN = /^\/[A-Za-z0-9._/-]{0,254}$/

type Kind = 'ssh' | 'local' | 'rclone'

const KINDS: readonly { value: Kind; name: string; line: string }[] = [
  {
    value: 'ssh',
    name: 'Another nOS or Linux machine',
    line: 'Over SSH. It needs Btrfs. Copies stay snapshots.',
  },
  {
    value: 'local',
    name: 'A local disk',
    line: 'A disk on this system. It needs Btrfs. Copies stay snapshots.',
  },
  {
    value: 'rclone',
    name: 'Cloud storage or a file server',
    line: 'S3, B2, SFTP or WebDAV. Copies are encrypted files, so it needs no Btrfs.',
  },
]

/** Whether content lies under the bottom edge of a scrolling area. */
function useContentBelow(ref: RefObject<HTMLElement | null>, deps: unknown[]): boolean {
  const [below, setBelow] = useState(false)
  useEffect(() => {
    const el = ref.current
    if (!el) return
    const check = () => setBelow(el.scrollTop + el.clientHeight < el.scrollHeight - 1)
    check()
    el.addEventListener('scroll', check)
    const ro = new ResizeObserver(check)
    ro.observe(el)
    for (const child of Array.from(el.children)) ro.observe(child)
    return () => {
      el.removeEventListener('scroll', check)
      ro.disconnect()
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, deps)
  return below
}

type Phase =
  | { kind: 'form' }
  | { kind: 'checking' }
  | { kind: 'failed'; message: string; code?: string }
  | { kind: 'recovery'; id: string; name: string; text: string; given: Date }

const destinationKeys = ['backup', 'destinations'] as const

export function AddDestinationDialog({
  open,
  onOpenChange,
}: {
  open: boolean
  onOpenChange: (o: boolean) => void
}) {
  const qc = useQueryClient()
  const [kind, setKind] = useState<Kind>('ssh')
  const [name, setName] = useState('')
  const [host, setHost] = useState('')
  const [port, setPort] = useState('22')
  const [user, setUser] = useState('')
  const [path, setPath] = useState('')
  const [key, setKey] = useState('')
  const [service, setService] = useState<Service>('s3')
  const [values, setValues] = useState<Values>(initialValues('s3'))
  const [tried, setTried] = useState(false)
  const [phase, setPhase] = useState<Phase>({ kind: 'form' })
  const errorFrame = useRef<HTMLDivElement>(null)
  const scroller = useRef<HTMLDivElement>(null)
  const contentBelow = useContentBelow(scroller, [kind, service, phase.kind, open])

  useEffect(() => {
    if (phase.kind === 'failed') errorFrame.current?.focus()
  }, [phase])

  const checking = phase.kind === 'checking'
  const locked = checking || phase.kind === 'recovery'

  const reset = () => {
    setKind('ssh')
    setName('')
    setHost('')
    setPort('22')
    setUser('')
    setPath('')
    setKey('')
    setService('s3')
    setValues(initialValues('s3'))
    setTried(false)
    setPhase({ kind: 'form' })
  }
  const close = () => {
    if (locked) return
    reset()
    onOpenChange(false)
  }

  const portNum = Number(port)
  const cloudProblems = problems(service, values)
  const valid =
    name.trim() !== '' &&
    (kind === 'rclone'
      ? Object.keys(cloudProblems).length === 0
      : PATH_PATTERN.test(path) &&
        (kind === 'local' ||
          (HOST_PATTERN.test(host) &&
            USER_PATTERN.test(user) &&
            portNum >= 1 &&
            portNum <= 65535 &&
            key.trim() !== '')))

  const request = (): CreateDestinationRequest =>
    kind === 'rclone'
      ? cloudRequest(name, service, values)
      : kind === 'ssh'
        ? { name: name.trim(), type: 'ssh', enabled: true, host, port: portNum, user, path }
        : { name: name.trim(), type: 'local', enabled: true, path }

  const submit = async () => {
    setTried(true)
    if (!valid || checking) return
    setPhase({ kind: 'checking' })
    try {
      const dest = await backupApi.destinations.create(request())
      if (kind === 'ssh' && key.trim())
        await backupApi.destinations.storeSSHKey(dest.id, { key: key.trim() + '\n' })
      qc.invalidateQueries({ queryKey: destinationKeys })
      if (kind === 'rclone' && dest.recovery) {
        // The secrets typed leave the form now; the recovery text stays
        // only until the dialog closes.
        setValues(initialValues(service))
        setPhase({
          kind: 'recovery',
          id: dest.id,
          name: dest.name,
          text: dest.recovery,
          given: dest.recovery_given_at ? new Date(dest.recovery_given_at) : new Date(),
        })
        return
      }
      toast.success(`Destination ${dest.name} added`)
      reset()
      onOpenChange(false)
    } catch (e) {
      setPhase({ kind: 'failed', message: getErrorMessage(e), code: (e as { code?: string }).code })
    }
  }

  const confirmSaved = async () => {
    if (phase.kind !== 'recovery') return
    await backupApi.destinations.recoverySaved(phase.id)
    qc.invalidateQueries({ queryKey: destinationKeys })
    toast.success(`${phase.name} is ready for copies`)
    reset()
    onOpenChange(false)
  }

  const block = (e: Event) => locked && e.preventDefault()

  return (
    <Dialog open={open} onOpenChange={(o) => (o ? onOpenChange(true) : close())}>
      <DialogContent
        className="flex max-h-[90dvh] max-w-lg flex-col [&>*]:min-w-0"
        hideClose={locked}
        onEscapeKeyDown={block}
        onPointerDownOutside={block}
        onInteractOutside={block}
      >
        <DialogHeader>
          <DialogTitle>Add destination</DialogTitle>
        </DialogHeader>

        {phase.kind === 'recovery' ? (
          <div className="-mx-6 min-h-0 flex-1 overflow-y-auto px-6">
            <RecoveryStep
              name={phase.name}
              text={phase.text}
              given={phase.given}
              onDone={confirmSaved}
            />
          </div>
        ) : (
          <>
            <div
              ref={scroller}
              className="-mx-6 min-h-0 flex-1 space-y-4 overflow-y-auto px-6 py-1"
              {...inertWhen(checking)}
            >
              <fieldset>
                <legend id="dest-kind-label" className="mb-2 text-sm font-medium">
                  Kind
                </legend>
                <div
                  role="radiogroup"
                  aria-labelledby="dest-kind-label"
                  className="divide-y divide-rule border-y border-rule"
                >
                  {KINDS.map((k) => (
                    <label
                      key={k.value}
                      className={`relative flex cursor-pointer items-start gap-3 py-3 pl-3 ${
                        kind === k.value
                          ? 'before:absolute before:inset-y-1 before:left-0 before:w-[2px] before:bg-ink'
                          : ''
                      }`}
                    >
                      <input
                        type="radio"
                        name="dest-kind"
                        className="mt-1 h-4 w-4"
                        checked={kind === k.value}
                        onChange={() => {
                          setKind(k.value)
                          setTried(false)
                          if (phase.kind === 'failed') setPhase({ kind: 'form' })
                        }}
                      />
                      <span>
                        <span className="block text-sm font-medium">{k.name}</span>
                        <span className="block text-sm text-muted-foreground">{k.line}</span>
                      </span>
                    </label>
                  ))}
                </div>
              </fieldset>

              <div className="space-y-2">
                <Label htmlFor="dest-name">Name</Label>
                <Input
                  id="dest-name"
                  value={name}
                  onChange={(e) => setName(e.target.value)}
                  placeholder={kind === 'rclone' ? 'Family backups' : 'Office NAS'}
                />
                {tried && name.trim() === '' && <p className="text-sm">Name is needed.</p>}
              </div>

              {kind === 'rclone' ? (
                <CloudFields
                  service={service}
                  onService={(s) => {
                    setService(s)
                    setValues(initialValues(s))
                    setTried(false)
                  }}
                  values={values}
                  onChange={(k, v) => setValues((old) => ({ ...old, [k]: v }))}
                  shown={tried ? cloudProblems : {}}
                />
              ) : (
                <SshOrLocalFields
                  kind={kind}
                  host={host}
                  setHost={setHost}
                  port={port}
                  setPort={setPort}
                  user={user}
                  setUser={setUser}
                  path={path}
                  setPath={setPath}
                  sshKey={key}
                  setKey={setKey}
                />
              )}
            </div>

            {/* The footer zone: a rule above it while the form runs under it. */}
            <div
              className={
                contentBelow ? '-mx-6 space-y-4 border-t border-rule px-6 pt-4' : 'space-y-4'
              }
            >
              {checking && kind === 'rclone' && (
                <p className="text-sm text-muted-foreground" aria-live="polite">
                  nOS writes the settings and tests the connection. This can take a few seconds.
                </p>
              )}
              {phase.kind === 'failed' && (
                <div
                  ref={errorFrame}
                  tabIndex={-1}
                  role="alert"
                  className="flex items-start gap-2 border border-status-failed p-3 text-sm outline-none"
                >
                  <FailedIcon className="mt-0.5 h-4 w-4 shrink-0 text-status-failed" />
                  <div className="min-w-0">
                    <p>
                      {kind === 'rclone'
                        ? 'The connection failed.'
                        : 'The destination was not added.'}
                    </p>
                    {kind === 'rclone' && failureLine(phase.code) && (
                      <p>{failureLine(phase.code)}</p>
                    )}
                    <p className="mt-1 font-mono text-muted-foreground [overflow-wrap:anywhere]">
                      {phase.message}
                    </p>
                  </div>
                </div>
              )}
              <DialogFooter>
                <button
                  type="button"
                  className="btn btn-line"
                  aria-disabled={checking}
                  onClick={close}
                >
                  Cancel
                </button>
                <button
                  type="button"
                  className="btn btn-primary"
                  aria-disabled={checking || (kind === 'rclone' ? tried && !valid : !valid)}
                  onClick={submit}
                >
                  {checking
                    ? kind === 'rclone'
                      ? 'Checking'
                      : 'Adding'
                    : phase.kind === 'failed'
                      ? 'Try again'
                      : 'Add destination'}
                </button>
              </DialogFooter>
            </div>
          </>
        )}
      </DialogContent>
    </Dialog>
  )
}

interface SshOrLocalProps {
  kind: 'ssh' | 'local'
  host: string
  setHost: (v: string) => void
  port: string
  setPort: (v: string) => void
  user: string
  setUser: (v: string) => void
  path: string
  setPath: (v: string) => void
  sshKey: string
  setKey: (v: string) => void
}

function SshOrLocalFields({
  kind,
  host,
  setHost,
  port,
  setPort,
  user,
  setUser,
  path,
  setPath,
  sshKey,
  setKey,
}: SshOrLocalProps) {
  return (
    <>
      {kind === 'ssh' && (
        <div className="grid grid-cols-[1fr_6rem] gap-2">
          <div className="space-y-2">
            <Label htmlFor="dest-host">Host</Label>
            <Input
              id="dest-host"
              value={host}
              onChange={(e) => setHost(e.target.value.trim())}
              placeholder="backup.example.com"
            />
          </div>
          <div className="space-y-2">
            <Label htmlFor="dest-port">Port</Label>
            <Input
              id="dest-port"
              inputMode="numeric"
              value={port}
              onChange={(e) => setPort(e.target.value.replace(/\D/g, ''))}
            />
          </div>
        </div>
      )}
      {kind === 'ssh' && (
        <div className="space-y-2">
          <Label htmlFor="dest-user">User on that machine</Label>
          <Input id="dest-user" value={user} onChange={(e) => setUser(e.target.value.trim())} />
        </div>
      )}
      <div className="space-y-2">
        <Label htmlFor="dest-path">{kind === 'ssh' ? 'Folder on that machine' : 'Folder'}</Label>
        <Input
          id="dest-path"
          value={path}
          onChange={(e) => setPath(e.target.value.trim())}
          placeholder={kind === 'ssh' ? '/backups/nos' : '/mnt/backup-disk/nos'}
        />
        {path && !PATH_PATTERN.test(path) && (
          <p className="text-sm text-destructive">
            An absolute path of letters, digits, '.', '_', '-' and '/'
          </p>
        )}
      </div>
      {kind === 'ssh' && (
        <div className="space-y-2">
          <Label htmlFor="dest-key">Private key</Label>
          <textarea
            id="dest-key"
            className="h-28 w-full rounded-md border border-input bg-background p-2 font-mono text-xs"
            value={sshKey}
            onChange={(e) => setKey(e.target.value)}
            placeholder="-----BEGIN OPENSSH PRIVATE KEY-----"
            spellCheck={false}
          />
          <p className="text-sm text-muted-foreground">
            The key nOS signs in with; its public half must be in that user's authorized_keys. The
            host's key is remembered on the first connection.
          </p>
        </div>
      )}
    </>
  )
}
