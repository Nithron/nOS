import { useEffect, useRef, useState } from 'react'
import { formatDateTime } from '@/lib/datetime'
import {
  getSchedules,
  updateSchedules,
  type Schedules,
  type SchedulesUpdate,
} from '@/api/schedules'
import { useNavigate } from 'react-router-dom'

type Field = keyof SchedulesUpdate

/** The maintenance timers, in the order shown. */
const FIELDS: { key: Field; label: string; placeholder: string; help: string }[] = [
  {
    key: 'smartScan',
    label: 'SMART scan',
    placeholder: 'Sun 03:00',
    help: 'Reads every disk\'s health. Examples: "Sun 03:00", "Wed 02:00"',
  },
  {
    key: 'smartTest',
    label: 'SMART self-test',
    placeholder: 'Sat 02:00',
    help: 'A short self-test on every disk, about two minutes each. Example: "Sat 02:00"',
  },
  {
    key: 'btrfsScrub',
    label: 'Btrfs scrub',
    placeholder: 'Sun *-*-01..07 03:00',
    help: 'Reads every pool\'s data and checks it against its checksums. Example: "Sun *-*-01..07 03:00" (first Sunday monthly)',
  },
]

const DEFAULTS: SchedulesUpdate = {
  smartScan: 'Sun 03:00',
  smartTest: 'Sat 02:00',
  btrfsScrub: 'Sun *-*-01..07 03:00',
}
const EMPTY: SchedulesUpdate = { smartScan: '', smartTest: '', btrfsScrub: '' }

function validateField(value: string): string | undefined {
  if (!value || value.trim() === '') return 'Required'
  if (value.length > 120) return 'Must be 120 characters or fewer'
  if (!/\s/.test(value)) return 'Must include a space between parts (e.g., weekday and time)'
  return undefined
}

export default function SettingsSchedules() {
  const [sched, setSched] = useState<Schedules | null>(null)
  const [draft, setDraft] = useState<SchedulesUpdate>(EMPTY)
  const [lastFstrim, setLastFstrim] = useState<string>('')
  const [saving, setSaving] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [fieldErrors, setFieldErrors] = useState<Partial<Record<Field, string>>>({})
  const nav = useNavigate()
  const refs = useRef<Partial<Record<Field, HTMLInputElement | null>>>({})

  useEffect(() => {
    getSchedules()
      .then((s) => {
        setSched(s)
        setDraft({
          smartScan: s.smartScan,
          smartTest: s.smartTest ?? DEFAULTS.smartTest,
          btrfsScrub: s.btrfsScrub,
        })
        if (s.lastFstrim) setLastFstrim(s.lastFstrim)
      })
      .catch(() => {})
  }, [])

  const onChange = (field: Field, val: string) => {
    setDraft((d) => ({ ...d, [field]: val }))
    setFieldErrors((fe) => ({ ...fe, [field]: undefined }))
  }

  const focusFirst = (errs: Partial<Record<Field, string>>) => {
    const first = FIELDS.find((f) => errs[f.key])
    if (first) refs.current[first.key]?.focus()
  }

  async function onSave() {
    setSaving(true)
    setError(null)
    const clientErrors: Partial<Record<Field, string>> = {}
    for (const f of FIELDS) clientErrors[f.key] = validateField(draft[f.key])
    setFieldErrors(clientErrors)
    if (FIELDS.some((f) => clientErrors[f.key])) {
      focusFirst(clientErrors)
      setSaving(false)
      return
    }
    try {
      const res = await updateSchedules(draft)
      setSched(res)
      setFieldErrors({})
      try {
        const { toast } = await import('@/components/ui/toast')
        toast.success('Schedules saved')
      } catch {}
    } catch (e: any) {
      if (e && typeof e === 'object' && (e.status === 400 || e.status === 422)) {
        setError(e?.message || 'Validation error')
        const details = (e.data && e.data.error && e.data.error.details) || {}
        const code = e.data && e.data.error && e.data.error.code
        const newFieldErrors: Partial<Record<Field, string>> = {}
        if (code === 'schedule.invalid' && details.field) {
          newFieldErrors[details.field as Field] =
            (details.hint as string | undefined) || 'Invalid schedule'
        }
        setFieldErrors((prev) => ({ ...prev, ...newFieldErrors }))
        focusFirst(newFieldErrors)
      } else {
        try {
          const { toast } = await import('@/components/ui/toast')
          toast.error('Failed to save schedules')
        } catch {}
      }
    } finally {
      setSaving(false)
    }
  }

  return (
    <div className="space-y-4">
      <div>
        <h1 className="screen-title">Schedules</h1>
        <p className="text-sm text-muted-foreground">
          System maintenance cadences (systemd OnCalendar).
        </p>
      </div>
      <div className="border border-hairline p-4 space-y-3">
        {FIELDS.map((f) => (
          <div key={f.key}>
            <label htmlFor={`sched-${f.key}`} className="block text-sm mb-1">
              {f.label}
            </label>
            <input
              id={`sched-${f.key}`}
              ref={(el) => {
                refs.current[f.key] = el
              }}
              name={f.key}
              placeholder={f.placeholder}
              className="w-full rounded border border-muted/30 bg-background px-2 py-1"
              value={draft[f.key]}
              onChange={(e) => onChange(f.key, e.target.value)}
              aria-invalid={!!fieldErrors[f.key]}
              aria-describedby={`${f.key}Help ${f.key}Err`}
            />
            <p id={`${f.key}Help`} className="mt-1 text-xs text-muted-foreground">
              {f.help}
            </p>
            {fieldErrors[f.key] && (
              <p id={`${f.key}Err`} className="mt-1 text-xs text-status-failed-text">
                {fieldErrors[f.key]}
              </p>
            )}
          </div>
        ))}
        {error && (
          <div className="border border-status-failed p-2 text-status-failed-text text-xs">
            {error}
          </div>
        )}
        {lastFstrim && (
          <div className="text-xs text-muted-foreground">
            Last fstrim: {formatDateTime(lastFstrim)}
          </div>
        )}
        <div className="flex gap-2">
          <button
            className="rounded bg-primary px-3 py-1 text-sm text-background disabled:opacity-50"
            disabled={saving}
            onClick={onSave}
          >
            Save
          </button>
          <button
            className="rounded border border-muted/30 px-3 py-1 text-sm"
            onClick={() => setDraft(DEFAULTS)}
          >
            Restore defaults
          </button>
          <button
            className="rounded border border-muted/30 px-3 py-1 text-sm"
            onClick={() => nav(-1)}
          >
            Cancel
          </button>
          {sched?.updatedAt && (
            <span className="ml-auto text-xs text-muted-foreground">
              Last updated: {sched.updatedAt}
            </span>
          )}
        </div>
      </div>
    </div>
  )
}
