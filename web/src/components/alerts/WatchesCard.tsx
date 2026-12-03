/**
 * What nOS watches (pre-v1 F-11, drawn by the site session): the seven
 * kinds on or off, and their numbers inside their sentences.
 */
import { useEffect, useState, type ReactNode } from 'react'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { Card } from '@/components/ui/card-enhanced'
import { Switch } from '@/components/ui/switch'
import { Mark } from '@/components/ui/pixel'
import { monitorApi } from '@/api/monitor'
import { getErrorMessage } from '@/lib/nos-client'
import { DEFAULT_SETTINGS, KINDS, settingsProblems, type AlertSettings } from './alertsModel'
import { Reading, Unread } from './CardState'

const KEY = ['monitor', 'alerts', 'settings'] as const

type Num = 'space_warning' | 'space_critical' | 'signin_failures' | 'signin_window_minutes'

function NumberField({
  field,
  label,
  value,
  onChange,
  bad,
}: {
  field: Num
  label: string
  value: number
  onChange: (f: Num, v: number) => void
  bad: boolean
}) {
  return (
    <input
      aria-label={label}
      inputMode="numeric"
      className="mx-1 inline-block h-7 w-14 border border-edge bg-page px-1 text-center align-baseline font-mono text-sm focus-visible:outline focus-visible:outline-2 focus-visible:outline-ink aria-[invalid=true]:border-status-failed"
      value={Number.isNaN(value) ? '' : String(value)}
      aria-invalid={bad || undefined}
      onChange={(e) =>
        onChange(field, e.target.value === '' ? NaN : Number(e.target.value.replace(/\D/g, '')))
      }
    />
  )
}

const same = (a: AlertSettings, b: AlertSettings) =>
  JSON.stringify({ ...a, off: [...(a.off ?? [])].sort() }) ===
  JSON.stringify({ ...b, off: [...(b.off ?? [])].sort() })

export function WatchesCard() {
  const qc = useQueryClient()
  const q = useQuery({ queryKey: KEY, queryFn: monitorApi.alerts.settings.get })
  const active = useQuery({
    queryKey: ['monitor', 'alerts', 'active'],
    queryFn: monitorApi.alerts.active,
  })
  const [draft, setDraft] = useState<AlertSettings | null>(null)
  const [state, setState] = useState<
    { kind: 'idle' } | { kind: 'saving' } | { kind: 'saved' } | { kind: 'failed'; message: string }
  >({ kind: 'idle' })

  const saved = q.data?.settings
  useEffect(() => {
    if (saved && !draft) setDraft({ ...saved, off: saved.off ?? [] })
  }, [saved]) // eslint-disable-line react-hooks/exhaustive-deps
  useEffect(() => {
    if (state.kind !== 'saved') return
    const t = setTimeout(() => setState({ kind: 'idle' }), 4000)
    return () => clearTimeout(t)
  }, [state])

  if (q.isError && !q.data)
    return (
      <Card
        title="What nOS watches"
        description="Each alert opens once and is resolved once. Nothing repeats while it is open."
      >
        <Unread
          sentence="What nOS watches could not be loaded."
          error={q.error}
          retry={() => q.refetch()}
        />
      </Card>
    )
  if (!saved || !draft)
    return (
      <Card
        title="What nOS watches"
        description="Each alert opens once and is resolved once. Nothing repeats while it is open."
      >
        <Reading what="what nOS watches" />
      </Card>
    )

  const problems = settingsProblems(draft)
  const changed = !same(draft, { ...saved, off: saved.off ?? [] })
  const isOn = (kind: string) => !(draft.off ?? []).includes(kind)
  const wasOn = (kind: string) => !(saved.off ?? []).includes(kind)
  const openOf = (kind: string) => (active.data?.alerts ?? []).filter((a) => a.kind === kind).length
  const setOn = (kind: string, on: boolean) =>
    setDraft(
      (d) =>
        d && { ...d, off: on ? (d.off ?? []).filter((k) => k !== kind) : [...(d.off ?? []), kind] },
    )
  const setNum = (f: Num, v: number) => setDraft((d) => d && { ...d, [f]: v })
  const num = (f: Num, label: string) => (
    <NumberField field={f} label={label} value={draft[f]} onChange={setNum} bad={!!problems[f]} />
  )

  const sentence: Record<string, ReactNode> = {
    'disk.smart': 'SMART reports that the disk will fail, or its last self-test failed.',
    'pool.degraded':
      'A device is missing (critical), or a device has read, write or checksum errors (warning).',
    'pool.scrub': "The pool's last scrub found errors.",
    'pool.space': (
      <>
        Warning at {num('space_warning', 'Warning at, percent used')} % used, critical at{' '}
        {num('space_critical', 'Critical at, percent used')} %. Resolved 5 points under each.
      </>
    ),
    'update.failed': 'Resolved when the next update is installed.',
    'backup.failed': 'One alert for each schedule or destination, resolved by its next success.',
    'signin.failed': (
      <>
        Warning at {num('signin_failures', 'Failed sign-ins')} failed sign-ins from one address
        within {num('signin_window_minutes', 'Within, minutes')} minutes. Resolved after as many
        quiet minutes.
      </>
    ),
  }
  const rowProblems: Record<string, string[]> = {
    'pool.space': [problems.space_warning, problems.space_critical].filter(Boolean) as string[],
    'signin.failed': [problems.signin_failures, problems.signin_window_minutes].filter(
      Boolean,
    ) as string[],
  }

  const save = async () => {
    if (!changed || Object.keys(problems).length > 0 || state.kind === 'saving') return
    setState({ kind: 'saving' })
    try {
      const r = await monitorApi.alerts.settings.put(draft)
      qc.setQueryData(KEY, r)
      qc.invalidateQueries({ queryKey: ['monitor', 'alerts', 'active'] })
      setDraft({ ...r.settings, off: r.settings.off ?? [] })
      setState({ kind: 'saved' })
    } catch (e) {
      setState({ kind: 'failed', message: getErrorMessage(e) })
    }
  }

  return (
    <Card
      title="What nOS watches"
      description="Each alert opens once and is resolved once. Nothing repeats while it is open."
    >
      <ul className="divide-y divide-hairline">
        {KINDS.map((k) => (
          <li
            key={k.kind}
            className="grid gap-x-4 gap-y-1 py-3 sm:grid-cols-[auto_minmax(0,1fr)_auto]"
          >
            <div>
              <Switch
                aria-label={k.name}
                checked={isOn(k.kind)}
                onCheckedChange={(on) => setOn(k.kind, on)}
              />
            </div>
            <div className="min-w-0">
              <p className="font-medium">{k.name}</p>
              <p className="text-sm">{sentence[k.kind]}</p>
              {!isOn(k.kind) && wasOn(k.kind) && openOf(k.kind) > 0 && (
                <p className="mt-1 text-sm text-muted-foreground">
                  Its open alerts close now, without a message to any channel.
                </p>
              )}
              {(rowProblems[k.kind] ?? []).map((p) => (
                <p key={p} className="mt-1 text-sm" role="alert">
                  {p}
                </p>
              ))}
            </div>
            <p className="text-sm text-muted-foreground sm:text-right">{k.severity}</p>
          </li>
        ))}
      </ul>
      <div className="mt-4 flex flex-wrap items-center justify-end gap-2 border-t border-hairline pt-4">
        {state.kind === 'saved' && (
          <span className="mr-auto flex items-center gap-2 text-sm" aria-live="polite">
            <Mark state="ok" />
            Saved
          </span>
        )}
        {state.kind === 'failed' && (
          <span className="mr-auto flex min-w-0 items-start gap-2 text-sm" role="alert">
            <Mark state="failed" className="mt-0.5 shrink-0" />
            <span className="min-w-0">
              Not saved.{' '}
              <span className="font-mono text-muted-foreground [overflow-wrap:anywhere]">
                {state.message}
              </span>
            </span>
          </span>
        )}
        <button
          type="button"
          className="btn btn-line"
          disabled={same(draft, DEFAULT_SETTINGS)}
          onClick={() => setDraft({ ...DEFAULT_SETTINGS, off: [] })}
        >
          Restore defaults
        </button>
        <button
          type="button"
          className="btn btn-primary"
          disabled={!changed}
          aria-disabled={Object.keys(problems).length > 0 || state.kind === 'saving'}
          onClick={save}
        >
          {state.kind === 'saving' ? 'Saving' : 'Save'}
        </button>
      </div>
    </Card>
  )
}
