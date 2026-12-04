/**
 * A write-only secret (pre-v1 F-11, the pattern of the cloud destination):
 * a new one is a password field with Show; a saved one is "Set." with
 * Replace and Remove, never a field holding ***.
 */
import { useState } from 'react'
import { Input } from '@/components/ui/input'
import type { Secret } from './channelForm'

export const SECRET_HELP = 'nOS keeps this readable by root only and never shows it again.'

interface SecretFieldProps {
  id: string
  label: string
  value: Secret
  onChange: (s: Secret) => void
  /** Help under the field, before the line about root. */
  help?: string
  disabled?: boolean
  /** Shown instead of the help while disabled: why. */
  disabledNote?: string
  /** A header's value can't be removed alone: its row is removed. */
  removable?: boolean
}

function Password({
  id,
  value,
  onChange,
  describedBy,
  disabled,
  label,
}: {
  id: string
  value: string
  onChange: (v: string) => void
  describedBy: string
  disabled?: boolean
  label: string
}) {
  const [shown, setShown] = useState(false)
  return (
    <div className="flex gap-2">
      <Input
        id={id}
        aria-labelledby={`${id}-label`}
        type={shown ? 'text' : 'password'}
        autoComplete="new-password"
        data-1p-ignore
        data-lpignore="true"
        spellCheck={false}
        className="font-mono disabled:border-hairline disabled:bg-ink/[.05]"
        value={value}
        disabled={disabled}
        onChange={(e) => onChange(e.target.value)}
        aria-describedby={describedBy}
      />
      <button
        type="button"
        className="btn btn-line shrink-0"
        aria-pressed={shown}
        disabled={disabled}
        onClick={() => setShown((s) => !s)}
      >
        {shown ? 'Hide' : 'Show'}
        <span className="sr-only"> the {label.toLowerCase()}</span>
      </button>
    </div>
  )
}

export function SecretField({
  id,
  label,
  value,
  onChange,
  help,
  disabled,
  disabledNote,
  removable = true,
}: SecretFieldProps) {
  const helpId = `${id}-help`
  return (
    <div className="space-y-2">
      <label id={`${id}-label`} htmlFor={id} className="block text-sm font-medium">
        {label}
      </label>
      {value.state === 'set' || value.state === 'removed' ? (
        <div className="flex flex-wrap items-center gap-2 text-sm">
          <span id={id} aria-labelledby={`${id}-label`}>
            {value.state === 'set' ? 'Set.' : 'Removed when you save.'}
          </span>
          {value.state === 'set' ? (
            <>
              <button
                type="button"
                className="btn btn-line"
                onClick={() => onChange({ state: 'replace', value: '' })}
              >
                Replace
              </button>
              {removable && (
                <button
                  type="button"
                  className="btn btn-line"
                  onClick={() => onChange({ state: 'removed' })}
                >
                  Remove
                </button>
              )}
            </>
          ) : (
            <button
              type="button"
              className="btn btn-line"
              onClick={() => onChange({ state: 'set' })}
            >
              Keep it
            </button>
          )}
        </div>
      ) : (
        <div className="space-y-2">
          <Password
            id={id}
            label={label}
            value={value.value}
            disabled={disabled}
            describedBy={helpId}
            onChange={(v) => onChange({ ...value, value: v })}
          />
          {value.state === 'replace' && (
            <button
              type="button"
              className="btn btn-line"
              onClick={() => onChange({ state: 'set' })}
            >
              Keep the old one
            </button>
          )}
        </div>
      )}
      <p id={helpId} className="text-sm text-muted-foreground">
        {disabled && disabledNote ? disabledNote : `${help ? `${help} ` : ''}${SECRET_HELP}`}
      </p>
    </div>
  )
}
