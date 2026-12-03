/**
 * The cloud kind's form (pre-v1 F-10, part c): the service, then its own
 * fields in one column. Secrets are password fields with Show, never
 * filled in by a saved password.
 */
import { useState } from 'react'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import {
  SECRET_HELP,
  SERVICES,
  shownFields,
  type Field,
  type Service,
  type Values,
} from './cloudModel'

interface CloudFieldsProps {
  service: Service
  onService: (s: Service) => void
  values: Values
  onChange: (key: string, value: string) => void
  /** Problems shown once the user tried to add. */
  shown: Record<string, string>
}

function SecretInput({
  id,
  label,
  value,
  onChange,
  describedBy,
}: {
  id: string
  label: string
  value: string
  onChange: (v: string) => void
  describedBy: string
}) {
  const [visible, setVisible] = useState(false)
  return (
    <div className="flex gap-2">
      <Input
        id={id}
        aria-labelledby={`${id}-label`}
        type={visible ? 'text' : 'password'}
        autoComplete="new-password"
        data-1p-ignore
        data-lpignore="true"
        spellCheck={false}
        className="font-mono"
        value={value}
        onChange={(e) => onChange(e.target.value)}
        aria-describedby={describedBy}
      />
      <button
        type="button"
        className="btn btn-line shrink-0"
        aria-pressed={visible}
        onClick={() => setVisible((v) => !v)}
      >
        {visible ? 'Hide' : 'Show'}
        <span className="sr-only"> the {label.toLowerCase()}</span>
      </button>
    </div>
  )
}

function FieldRow({
  f,
  values,
  onChange,
  problem,
}: {
  f: Field
  values: Values
  onChange: (k: string, v: string) => void
  problem?: string
}) {
  const id = `cloud-${f.key}`
  const helpId = `${id}-help`
  const errId = `${id}-error`
  const describedBy = [f.help || f.secret ? helpId : '', problem ? errId : '']
    .filter(Boolean)
    .join(' ')
  const value = values[f.key] ?? ''
  return (
    <div className="space-y-2">
      <Label id={`${id}-label`} htmlFor={id}>
        {f.label}
      </Label>
      {f.choices ? (
        <select
          id={id}
          aria-labelledby={`${id}-label`}
          className="field"
          value={value}
          onChange={(e) => onChange(f.key, e.target.value)}
        >
          {f.choices.map((c) => (
            <option key={c.value} value={c.value}>
              {c.label}
            </option>
          ))}
        </select>
      ) : f.secret ? (
        <SecretInput
          id={id}
          label={f.label}
          value={value}
          onChange={(v) => onChange(f.key, v)}
          describedBy={describedBy}
        />
      ) : (
        <Input
          id={id}
          aria-labelledby={`${id}-label`}
          className="font-mono"
          autoComplete="off"
          spellCheck={false}
          inputMode={f.numeric ? 'numeric' : undefined}
          value={value}
          onChange={(e) =>
            onChange(f.key, f.numeric ? e.target.value.replace(/\D/g, '') : e.target.value)
          }
          aria-describedby={describedBy || undefined}
          aria-invalid={problem ? true : undefined}
        />
      )}
      {(f.help || f.secret) && (
        <p id={helpId} className="text-sm text-muted-foreground">
          {f.secret ? SECRET_HELP : f.help}
          {f.example && (
            <>
              {' '}
              <span className="font-mono [overflow-wrap:anywhere]">{f.example}</span>
            </>
          )}
        </p>
      )}
      {problem && (
        <p id={errId} className="text-sm">
          {problem}
        </p>
      )}
    </div>
  )
}

export function CloudFields({ service, onService, values, onChange, shown }: CloudFieldsProps) {
  return (
    <div className="space-y-4">
      <p className="text-sm text-muted-foreground">
        Copies there are encrypted files, not snapshots. nOS makes the keys and gives them to you
        once, as a recovery text, when the destination is added.
      </p>
      <div className="space-y-2">
        <Label htmlFor="cloud-service">Service</Label>
        <select
          id="cloud-service"
          className="field"
          value={service}
          onChange={(e) => onService(e.target.value as Service)}
          aria-describedby={service === 'sftp' ? 'cloud-service-help' : undefined}
        >
          {SERVICES.map((s) => (
            <option key={s.value} value={s.value}>
              {s.label}
            </option>
          ))}
        </select>
        {service === 'sftp' && (
          <p id="cloud-service-help" className="text-sm text-muted-foreground">
            For another nOS or Linux machine with Btrfs, choose that kind instead: its copies stay
            snapshots.
          </p>
        )}
      </div>
      {shownFields(service, values).map((f) => (
        <FieldRow
          key={`${service}-${f.key}`}
          f={f}
          values={values}
          onChange={onChange}
          problem={shown[f.key]}
        />
      ))}
    </div>
  )
}
