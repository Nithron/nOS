/**
 * Add or edit a channel (pre-v1 F-11, drawn by the site session). A test
 * uses the form's values before they are saved.
 */
import { useEffect, useRef, useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Mark } from '@/components/ui/pixel'
import {
  Dialog,
  DialogContent,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { monitorApi } from '@/api/monitor'
import { systemApi } from '@/api/system'
import type { NotificationChannel } from '@/api/monitor.types'
import { getErrorMessage } from '@/lib/nos-client'
import { inertWhen } from '@/components/backup/restore/restoreModel'
import {
  formFromChannel,
  formProblems,
  newForm,
  toChannel,
  type Form,
  type Kind,
} from './channelForm'
import { DeliveryFields, EmailFields, NtfyFields, WebhookFields } from './ChannelFields'
import { useContentBelow } from './useContentBelow'

const KINDS: readonly { value: Kind; name: string; line: string }[] = [
  { value: 'email', name: 'Email', line: 'To one or more addresses, through your mail server.' },
  { value: 'webhook', name: 'Webhook', line: 'A JSON request to an address of yours.' },
  { value: 'ntfy', name: 'ntfy', line: 'A push to a topic on an ntfy server.' },
]

type Phase =
  | { kind: 'idle' }
  | { kind: 'saving' }
  | { kind: 'testing' }
  | { kind: 'tested' }
  | { kind: 'failed'; what: 'save' | 'test'; message: string }

interface ChannelDialogProps {
  /** null: closed; 'new': add; a channel: edit it. */
  editing: NotificationChannel | 'new' | null
  onClose: () => void
  onSaved: () => void
}

export function ChannelDialog({ editing, onClose, onSaved }: ChannelDialogProps) {
  const open = editing !== null
  const isNew = editing === 'new'
  const [form, setForm] = useState<Form>(newForm('email'))
  const [tried, setTried] = useState(false)
  const [phase, setPhase] = useState<Phase>({ kind: 'idle' })
  const frame = useRef<HTMLDivElement>(null)
  const scroller = useRef<HTMLDivElement>(null)
  const below = useContentBelow(scroller, [form.kind, open, phase.kind])
  const zone = useQuery({
    queryKey: ['system', 'timezone'],
    queryFn: systemApi.timezone,
    enabled: open,
    staleTime: 600_000,
  })

  useEffect(() => {
    if (!open) return
    setForm(editing === 'new' ? newForm('email') : formFromChannel(editing))
    setTried(false)
    setPhase({ kind: 'idle' })
  }, [editing]) // eslint-disable-line react-hooks/exhaustive-deps
  useEffect(() => {
    if (phase.kind === 'failed') frame.current?.focus()
  }, [phase])

  const busy = phase.kind === 'saving' || phase.kind === 'testing'
  const problems = formProblems(form)
  const shown = tried ? problems : {}
  const ready = Object.keys(problems).length === 0
  const body = (): Partial<NotificationChannel> => ({
    ...toChannel(form),
    ...(isNew || !editing ? {} : { id: editing.id }),
  })

  const save = async () => {
    setTried(true)
    if (!ready || busy) return
    setPhase({ kind: 'saving' })
    try {
      if (isNew || !editing) await monitorApi.alerts.channels.create(body())
      else await monitorApi.alerts.channels.update(editing.id, body())
      onSaved()
      onClose()
    } catch (e) {
      setPhase({ kind: 'failed', what: 'save', message: getErrorMessage(e) })
    }
  }
  const test = async () => {
    setTried(true)
    if (!ready || busy) return
    setPhase({ kind: 'testing' })
    try {
      const r = await monitorApi.alerts.channels.testForm(body())
      setPhase(
        r.success ? { kind: 'tested' } : { kind: 'failed', what: 'test', message: r.error ?? '' },
      )
    } catch (e) {
      setPhase({ kind: 'failed', what: 'test', message: getErrorMessage(e) })
    }
  }
  const block = (e: Event) => busy && e.preventDefault()
  const title = isNew || !editing ? 'Add channel' : `Edit ${editing.name}`

  return (
    <Dialog open={open} onOpenChange={(o) => !o && !busy && onClose()}>
      <DialogContent
        className="flex max-h-[90dvh] max-w-lg flex-col [&>*]:min-w-0"
        hideClose={busy}
        onEscapeKeyDown={block}
        onPointerDownOutside={block}
        onInteractOutside={block}
      >
        <DialogHeader>
          <DialogTitle>{title}</DialogTitle>
        </DialogHeader>
        <div
          ref={scroller}
          className="-mx-6 min-h-0 flex-1 space-y-4 overflow-y-auto px-6 py-1"
          {...inertWhen(busy)}
        >
          {isNew && (
            <fieldset>
              <legend id="ch-kind-label" className="mb-2 text-sm font-medium">
                Kind
              </legend>
              <div
                role="radiogroup"
                aria-labelledby="ch-kind-label"
                className="divide-y divide-rule border-y border-rule"
              >
                {KINDS.map((k) => (
                  <label
                    key={k.value}
                    className={`relative flex cursor-pointer items-start gap-3 py-3 pl-3 ${
                      form.kind === k.value
                        ? 'before:absolute before:inset-y-1 before:left-0 before:w-[2px] before:bg-ink'
                        : ''
                    }`}
                  >
                    <input
                      type="radio"
                      name="ch-kind"
                      className="mt-1 h-4 w-4"
                      checked={form.kind === k.value}
                      onChange={() => {
                        setForm((f) => ({ ...newForm(k.value), name: f.name }))
                        setTried(false)
                        setPhase({ kind: 'idle' })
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
          )}
          <div className="space-y-2">
            <Label htmlFor="ch-name">Name</Label>
            <Input
              id="ch-name"
              value={form.name}
              onChange={(e) => setForm((f) => ({ ...f, name: e.target.value }))}
              aria-describedby="ch-name-err"
            />
            {shown.name && (
              <p id="ch-name-err" className="text-sm">
                {shown.name}
              </p>
            )}
          </div>
          {form.kind === 'email' && <EmailFields form={form} set={setForm} problems={shown} />}
          {form.kind === 'webhook' && <WebhookFields form={form} set={setForm} problems={shown} />}
          {form.kind === 'ntfy' && <NtfyFields form={form} set={setForm} problems={shown} />}
          <DeliveryFields form={form} set={setForm} problems={shown} zone={zone.data?.timezone} />
        </div>

        <div className={below ? '-mx-6 space-y-4 border-t border-rule px-6 pt-4' : 'space-y-4'}>
          {phase.kind === 'tested' && (
            <p className="flex items-center gap-2 text-sm" aria-live="polite">
              <Mark state="ok" />
              Test sent. Check that it arrived.
            </p>
          )}
          {phase.kind === 'failed' && (
            <div
              ref={frame}
              tabIndex={-1}
              role="alert"
              className="flex items-start gap-2 border border-status-failed p-3 text-sm outline-none"
            >
              <Mark state="failed" className="mt-0.5 shrink-0" />
              <div className="min-w-0">
                <p>
                  {phase.what === 'save' ? 'The channel was not saved.' : 'The test was not sent.'}
                </p>
                {phase.message && (
                  <p className="mt-1 font-mono text-muted-foreground [overflow-wrap:anywhere]">
                    {phase.message}
                  </p>
                )}
              </div>
            </div>
          )}
          <DialogFooter className="sm:justify-between">
            <button type="button" className="btn btn-line" aria-disabled={busy} onClick={test}>
              {phase.kind === 'testing' ? 'Sending a test' : 'Send a test'}
            </button>
            <div className="flex flex-col-reverse gap-2 sm:flex-row">
              <button
                type="button"
                className="btn btn-line"
                aria-disabled={busy}
                onClick={() => !busy && onClose()}
              >
                Cancel
              </button>
              <button
                type="button"
                className="btn btn-primary"
                aria-disabled={busy || (tried && !ready)}
                onClick={save}
              >
                {phase.kind === 'saving' ? 'Saving' : isNew ? 'Add channel' : 'Save'}
              </button>
            </div>
          </DialogFooter>
        </div>
      </DialogContent>
    </Dialog>
  )
}
