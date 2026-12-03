/**
 * Changing one interface: DHCP or a static address (pre-v1 found 131). The
 * dialog keeps its height whichever mode is picked: with Automatic the
 * three values stand where the fields are, as what DHCP gives now.
 */
import { useState, type ReactNode } from 'react'
import { FailedIcon, WarningIcon } from '@/components/icons'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { RadioGroup, RadioGroupItem } from '@/components/ui/radio-group'
import {
  connectedThrough,
  isIPv4,
  isIPv4WithPrefix,
  type InterfaceChange,
  type NetInterface,
} from '@/api/network'

type Mode = 'dhcp' | 'static'

interface Values {
  address: string
  gateway: string
  dns: string
}

type Errors = Partial<Record<keyof Values, string>>

function validate(v: Values): Errors {
  const e: Errors = {}
  if (!isIPv4WithPrefix(v.address.trim()))
    e.address = 'An address with its prefix, such as 192.168.1.50/24.'
  if (v.gateway.trim() && !isIPv4(v.gateway.trim())) e.gateway = 'An address such as 192.168.1.1.'
  const dns = v.dns.trim().split(/\s+/).filter(Boolean)
  if (dns.some((d) => !isIPv4(d))) e.dns = 'Addresses such as 192.168.1.1, separated by a space.'
  return e
}

const dnsList = (s: string) => s.trim().split(/\s+/).filter(Boolean)

interface FieldProps {
  id: string
  label: string
  hint?: string
  error?: string
  editable: boolean
  value: string
  placeholder?: string
  onChange: (v: string) => void
}

function Field({ id, label, hint, error, editable, value, placeholder, onChange }: FieldProps) {
  const describedBy =
    [hint && editable && `${id}-hint`, error && `${id}-error`].filter(Boolean).join(' ') ||
    undefined
  return (
    <div>
      <Label id={`${id}-label`} htmlFor={editable ? id : undefined} className="mb-1 block">
        {label}
      </Label>
      {editable ? (
        <Input
          id={id}
          aria-labelledby={`${id}-label`}
          className="font-mono"
          value={value}
          placeholder={placeholder}
          aria-invalid={error ? true : undefined}
          aria-describedby={describedBy}
          onChange={(e) => onChange(e.target.value)}
        />
      ) : (
        // Same height as the field: picking a mode moves nothing.
        <p className="flex h-10 items-center border border-transparent px-3 font-mono text-ink-2">
          {value || 'none'}
        </p>
      )}
      {hint && (
        // Under a value nobody can type into, the hint keeps its room but
        // not its words: the dialog's height doesn't move.
        <p
          id={`${id}-hint`}
          className={`mt-1 text-sm text-muted-foreground ${editable ? '' : 'invisible'}`}
          aria-hidden={editable ? undefined : true}
        >
          {hint}
        </p>
      )}
      {error && editable && (
        <p
          id={`${id}-error`}
          className="mt-1 flex items-start gap-2 text-sm text-status-failed-text"
        >
          <FailedIcon className="mt-0.5 h-4 w-4 shrink-0 text-status-failed" />
          <span>{error}</span>
        </p>
      )}
    </div>
  )
}

interface InterfaceDialogProps {
  iface: NetInterface
  busy: boolean
  /** The failure of the last Apply, shown above the buttons. */
  failure?: string
  onApply: (change: Omit<InterfaceChange, 'confirm_token'>) => void
  onClose: () => void
}

function Row({ children }: { children: ReactNode }) {
  return <div className="space-y-4">{children}</div>
}

export function InterfaceDialog({ iface, busy, failure, onApply, onClose }: InterfaceDialogProps) {
  const current: Values = {
    address: iface.ipv4_address?.[0] ?? '',
    gateway: iface.gateway ?? '',
    dns: (iface.dns ?? []).join(' '),
  }
  const [mode, setMode] = useState<Mode>(iface.dhcp ? 'dhcp' : 'static')
  const [values, setValues] = useState<Values>(current)
  const [touched, setTouched] = useState(false)
  const errors = mode === 'static' ? validate(values) : {}
  const valid = Object.keys(errors).length === 0
  const changed =
    mode !== (iface.dhcp ? 'dhcp' : 'static') ||
    (mode === 'static' &&
      (values.address.trim() !== current.address ||
        values.gateway.trim() !== current.gateway ||
        dnsList(values.dns).join(' ') !== current.dns))
  const ready = valid && changed && !busy
  const shown = touched ? errors : {}

  const set = (k: keyof Values) => (v: string) => {
    setTouched(true)
    setValues((prev) => ({ ...prev, [k]: v }))
  }

  const apply = () => {
    setTouched(true)
    if (!ready) return
    if (mode === 'dhcp') {
      onApply({ dhcp: true })
      return
    }
    onApply({
      dhcp: false,
      ipv4_address: values.address.trim(),
      ipv4_gateway: values.gateway.trim() || undefined,
      dns: dnsList(values.dns),
    })
  }

  return (
    <Dialog open onOpenChange={(open) => !open && !busy && onClose()}>
      <DialogContent
        tabIndex={-1}
        // Focus starts on the dialog, not on its first button.
        onOpenAutoFocus={(e) => {
          e.preventDefault()
          ;(e.currentTarget as HTMLElement | null)?.focus()
        }}
      >
        <DialogHeader>
          <DialogTitle className="font-mono">{iface.name}</DialogTitle>
          <DialogDescription>How this interface gets its address.</DialogDescription>
        </DialogHeader>
        <Row>
          <RadioGroup
            value={mode}
            onValueChange={(v) => setMode(v as Mode)}
            aria-label="Address"
            className="gap-3"
          >
            <label className="flex items-center gap-3">
              <RadioGroupItem value="dhcp" />
              <span>Automatic (DHCP)</span>
            </label>
            <label className="flex items-center gap-3">
              <RadioGroupItem value="static" />
              <span>Static</span>
            </label>
          </RadioGroup>
          <Field
            id="if-address"
            label="Address with prefix"
            placeholder="192.168.1.50/24"
            editable={mode === 'static'}
            value={values.address}
            error={shown.address}
            onChange={set('address')}
          />
          <Field
            id="if-gateway"
            label="Gateway"
            editable={mode === 'static'}
            value={values.gateway}
            error={shown.gateway}
            onChange={set('gateway')}
          />
          <Field
            id="if-dns"
            label="DNS servers"
            hint="One or more, separated by a space."
            editable={mode === 'static'}
            value={values.dns}
            error={shown.dns}
            onChange={set('dns')}
          />
          {connectedThrough(iface) && (
            <p className="flex items-start gap-2 text-sm">
              <WarningIcon className="mt-0.5 h-4 w-4 shrink-0 text-status-warning" />
              <span>
                You are connected through this address. If it changes, this page shows you where to
                go.
              </span>
            </p>
          )}
          <p className="text-sm text-muted-foreground">
            After Apply, nOS waits 90 seconds for the change to be kept. If nobody keeps it, the
            previous settings come back by themselves.
          </p>
          {failure && (
            <p role="alert" className="flex items-start gap-2 text-sm">
              <FailedIcon className="mt-0.5 h-4 w-4 shrink-0 text-status-failed" />
              <span>
                The change was not made.
                <span className="block text-muted-foreground">{failure}</span>
              </span>
            </p>
          )}
        </Row>
        <DialogFooter>
          <button type="button" className="btn" onClick={onClose} disabled={busy}>
            Cancel
          </button>
          <button
            type="button"
            className="btn btn-primary"
            onClick={apply}
            aria-disabled={!ready}
            disabled={busy}
          >
            {busy ? 'Applying' : 'Apply'}
          </button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
