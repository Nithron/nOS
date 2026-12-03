/**
 * The fields of each kind of channel (pre-v1 F-11, drawn by the site
 * session): email, webhook, ntfy, then quiet hours and the hourly limit.
 */
import type { ReactNode } from 'react'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Mark } from '@/components/ui/pixel'
import { SAMPLE_BODY } from './alertsModel'
import {
  defaultPort,
  NTFY_PRIORITIES,
  passwordAllowed,
  unencrypted,
  type Form,
  type Security,
} from './channelForm'
import { SecretField } from './SecretField'

type Set = (f: (old: Form) => Form) => void

function Help({ id, children }: { id?: string; children: ReactNode }) {
  return (
    <p id={id} className="text-sm text-muted-foreground">
      {children}
    </p>
  )
}

function Problem({ id, text }: { id: string; text?: string }) {
  return text ? (
    <p id={id} className="text-sm">
      {text}
    </p>
  ) : null
}

function Unsafe({ children }: { children: ReactNode }) {
  return (
    <p className="flex items-center gap-2 text-sm">
      <Mark state="warning" className="shrink-0" />
      {children}
    </p>
  )
}

export function EmailFields({
  form,
  set,
  problems,
}: {
  form: Form
  set: Set
  problems: Record<string, string>
}) {
  const e = form.email
  const edit = (patch: Partial<Form['email']>) =>
    set((f) => ({ ...f, email: { ...f.email, ...patch } }))
  const pwOk = passwordAllowed(e)
  return (
    <>
      <div className="space-y-2">
        <Label htmlFor="ch-host">Host</Label>
        <Input
          id="ch-host"
          className="font-mono"
          autoComplete="off"
          spellCheck={false}
          value={e.host}
          onChange={(ev) => edit({ host: ev.target.value })}
          aria-describedby="ch-host-err"
        />
        <Problem id="ch-host-err" text={problems.host} />
      </div>
      <div className="space-y-2">
        <Label htmlFor="ch-security">Security</Label>
        <select
          id="ch-security"
          className="field"
          value={e.security}
          onChange={(ev) => {
            const security = ev.target.value as Security
            edit({ security, ...(e.portTyped ? {} : { port: defaultPort(security) }) })
          }}
        >
          <option value="tls">TLS on connect</option>
          <option value="starttls">STARTTLS</option>
          <option value="none">None (unsafe)</option>
        </select>
        {e.security === 'none' && <Unsafe>Mail goes over the network unencrypted.</Unsafe>}
      </div>
      <div className="space-y-2">
        <Label htmlFor="ch-port">Port</Label>
        <Input
          id="ch-port"
          className="w-28 font-mono"
          inputMode="numeric"
          value={e.port}
          onChange={(ev) => edit({ port: ev.target.value.replace(/\D/g, ''), portTyped: true })}
          aria-describedby="ch-port-err"
        />
        <Problem id="ch-port-err" text={problems.port} />
      </div>
      <div className="space-y-2">
        <Label htmlFor="ch-user">User</Label>
        <Input
          id="ch-user"
          className="font-mono disabled:border-hairline disabled:bg-ink/[.05]"
          autoComplete="off"
          spellCheck={false}
          value={e.user}
          disabled={!pwOk}
          onChange={(ev) => edit({ user: ev.target.value })}
        />
      </div>
      <SecretField
        id="ch-password"
        label="Password"
        value={e.password}
        onChange={(password) => edit({ password })}
        disabled={!pwOk}
        disabledNote="nOS sends no password without encryption, except to this machine."
      />
      <div className="space-y-2">
        <Label htmlFor="ch-from">From</Label>
        <Input
          id="ch-from"
          className="font-mono"
          autoComplete="off"
          spellCheck={false}
          value={e.from}
          onChange={(ev) => edit({ from: ev.target.value })}
          aria-describedby="ch-from-err"
        />
        <Problem id="ch-from-err" text={problems.from} />
      </div>
      <fieldset className="space-y-2">
        <legend className="mb-2 text-sm font-medium">To</legend>
        {e.to.map((addr, i) => (
          <div key={i} className="flex gap-2">
            <Input
              aria-label={`To, address ${i + 1}`}
              className="font-mono"
              autoComplete="off"
              spellCheck={false}
              value={addr}
              onChange={(ev) => edit({ to: e.to.map((t, j) => (j === i ? ev.target.value : t)) })}
            />
            {i > 0 && (
              <button
                type="button"
                className="btn btn-line shrink-0"
                onClick={() => edit({ to: e.to.filter((_, j) => j !== i) })}
              >
                Remove<span className="sr-only"> address {i + 1}</span>
              </button>
            )}
          </div>
        ))}
        <button type="button" className="btn btn-line" onClick={() => edit({ to: [...e.to, ''] })}>
          Add address
        </button>
        <Problem id="ch-to-err" text={problems.to} />
      </fieldset>
      <div className="space-y-2">
        <Label htmlFor="ch-subject">Subject</Label>
        <Input
          id="ch-subject"
          value={e.subject}
          onChange={(ev) => edit({ subject: ev.target.value })}
          aria-describedby="ch-subject-help"
        />
        <Help id="ch-subject-help">
          Leave empty to use the alert's title. A resolved alert's subject begins with Resolved.
        </Help>
      </div>
    </>
  )
}

export function WebhookFields({
  form,
  set,
  problems,
}: {
  form: Form
  set: Set
  problems: Record<string, string>
}) {
  const w = form.webhook
  const edit = (patch: Partial<Form['webhook']>) =>
    set((f) => ({ ...f, webhook: { ...f.webhook, ...patch } }))
  return (
    <>
      <div className="space-y-2">
        <Label htmlFor="ch-url">URL</Label>
        <Input
          id="ch-url"
          className="font-mono"
          autoComplete="off"
          spellCheck={false}
          value={w.url}
          onChange={(ev) => edit({ url: ev.target.value })}
          aria-describedby="ch-url-err"
        />
        {unencrypted(w.url) && <Unsafe>Unencrypted.</Unsafe>}
        <Problem id="ch-url-err" text={problems.url} />
      </div>
      <SecretField
        id="ch-secret"
        label="Signing secret"
        value={w.secret}
        onChange={(secret) => edit({ secret })}
        help="Each request is signed with HMAC-SHA256 of its body, in hex, in the header X-Signature."
      />
      <fieldset className="space-y-3">
        <legend className="mb-2 text-sm font-medium">Extra headers</legend>
        {w.headers.map((h, i) => (
          <div key={i} className="space-y-2 border-l border-rule pl-3">
            <span id={`ch-header-name-${i}`} className="block text-sm font-medium">
              Name
            </span>
            <div className="flex gap-2">
              <Input
                aria-labelledby={`ch-header-name-${i}`}
                className="font-mono"
                autoComplete="off"
                spellCheck={false}
                value={h.name}
                placeholder="Authorization"
                onChange={(ev) =>
                  edit({
                    headers: w.headers.map((x, j) =>
                      j === i ? { ...x, name: ev.target.value } : x,
                    ),
                  })
                }
              />
              <button
                type="button"
                className="btn btn-line shrink-0"
                onClick={() => edit({ headers: w.headers.filter((_, j) => j !== i) })}
              >
                Remove<span className="sr-only"> header {i + 1}</span>
              </button>
            </div>
            <SecretField
              id={`ch-header-${i}`}
              label="Value"
              removable={false}
              value={h.value}
              onChange={(value) =>
                edit({ headers: w.headers.map((x, j) => (j === i ? { ...x, value } : x)) })
              }
            />
          </div>
        ))}
        <button
          type="button"
          className="btn btn-line"
          onClick={() =>
            edit({ headers: [...w.headers, { name: '', value: { state: 'new', value: '' } }] })
          }
        >
          Add header
        </button>
        <Problem id="ch-headers-err" text={problems.headers} />
      </fieldset>
      <Help>A JSON POST, 10 seconds at most. Redirects are not followed.</Help>
      <details className="text-sm">
        <summary className="cursor-pointer underline decoration-ink-2 underline-offset-4">
          What nOS sends
        </summary>
        <pre className="mt-2 whitespace-pre-wrap border border-rule p-3 font-mono text-xs [overflow-wrap:anywhere]">
          {SAMPLE_BODY}
        </pre>
      </details>
    </>
  )
}

export function NtfyFields({
  form,
  set,
  problems,
}: {
  form: Form
  set: Set
  problems: Record<string, string>
}) {
  const n = form.ntfy
  const edit = (patch: Partial<Form['ntfy']>) =>
    set((f) => ({ ...f, ntfy: { ...f.ntfy, ...patch } }))
  return (
    <>
      <div className="space-y-2">
        <Label htmlFor="ch-server">Server URL</Label>
        <Input
          id="ch-server"
          className="font-mono"
          autoComplete="off"
          spellCheck={false}
          value={n.server}
          onChange={(ev) => edit({ server: ev.target.value })}
          aria-describedby="ch-server-help ch-server-err"
        />
        <Help id="ch-server-help">
          For example <span className="font-mono">https://ntfy.sh</span>
        </Help>
        <Problem id="ch-server-err" text={problems.server} />
      </div>
      <div className="space-y-2">
        <Label htmlFor="ch-topic">Topic</Label>
        <Input
          id="ch-topic"
          className="font-mono"
          autoComplete="off"
          spellCheck={false}
          value={n.topic}
          onChange={(ev) => edit({ topic: ev.target.value })}
          aria-describedby="ch-topic-help ch-topic-err"
        />
        <Help id="ch-topic-help">
          Use a topic nobody can guess, or a server with access control.
        </Help>
        <Problem id="ch-topic-err" text={problems.topic} />
      </div>
      <div className="space-y-2">
        <Label htmlFor="ch-priority">Priority</Label>
        <select
          id="ch-priority"
          className="field"
          value={n.priority}
          onChange={(ev) => edit({ priority: Number(ev.target.value) })}
        >
          {NTFY_PRIORITIES.map((p) => (
            <option key={p.value} value={p.value}>
              {p.label}
            </option>
          ))}
        </select>
      </div>
      <div className="space-y-2">
        <Label htmlFor="ch-signin">Sign in</Label>
        <select
          id="ch-signin"
          className="field"
          value={n.signin}
          onChange={(ev) => edit({ signin: ev.target.value as Form['ntfy']['signin'] })}
        >
          <option value="none">None</option>
          <option value="user">User and password</option>
          <option value="token">Token</option>
        </select>
      </div>
      {n.signin === 'user' && (
        <>
          <div className="space-y-2">
            <Label htmlFor="ch-ntfy-user">User</Label>
            <Input
              id="ch-ntfy-user"
              className="font-mono"
              autoComplete="off"
              spellCheck={false}
              value={n.user}
              onChange={(ev) => edit({ user: ev.target.value })}
            />
          </div>
          <SecretField
            id="ch-ntfy-password"
            label="Password"
            value={n.password}
            onChange={(password) => edit({ password })}
          />
        </>
      )}
      {n.signin === 'token' && (
        <SecretField
          id="ch-ntfy-token"
          label="Token"
          value={n.token}
          onChange={(token) => edit({ token })}
        />
      )}
    </>
  )
}

export function DeliveryFields({
  form,
  set,
  problems,
  zone,
}: {
  form: Form
  set: Set
  problems: Record<string, string>
  zone?: string
}) {
  const q = form.quiet
  const editQuiet = (patch: Partial<Form['quiet']>) =>
    set((f) => ({ ...f, quiet: { ...f.quiet, ...patch } }))
  return (
    <>
      <fieldset className="space-y-2">
        <legend className="sr-only">Quiet hours</legend>
        <label className="flex items-center gap-2 text-sm">
          <input
            type="checkbox"
            checked={q.on}
            onChange={(ev) => editQuiet({ on: ev.target.checked })}
          />
          Hold alerts during quiet hours
        </label>
        {q.on && (
          <div className="flex flex-wrap gap-3">
            <div className="space-y-1">
              <Label htmlFor="ch-quiet-from">From</Label>
              <Input
                id="ch-quiet-from"
                type="time"
                className="w-32 font-mono"
                value={q.from}
                onChange={(ev) => editQuiet({ from: ev.target.value })}
              />
            </div>
            <div className="space-y-1">
              <Label htmlFor="ch-quiet-to">To</Label>
              <Input
                id="ch-quiet-to"
                type="time"
                className="w-32 font-mono"
                value={q.to}
                onChange={(ev) => editQuiet({ to: ev.target.value })}
              />
            </div>
          </div>
        )}
        <Help>
          Alerts wait and go when the quiet hours end, critical ones too. Times are this NAS's time
          zone
          {zone ? (
            <>
              , <span className="font-mono">{zone}</span>
            </>
          ) : null}
          .
        </Help>
        <Problem id="ch-quiet-err" text={problems.quiet} />
      </fieldset>
      <div className="space-y-2">
        <Label htmlFor="ch-rate">At most per hour</Label>
        <Input
          id="ch-rate"
          className="w-28 font-mono"
          inputMode="numeric"
          value={form.rateLimit}
          onChange={(ev) => set((f) => ({ ...f, rateLimit: ev.target.value.replace(/\D/g, '') }))}
          aria-describedby="ch-rate-help ch-rate-err"
        />
        <Help id="ch-rate-help">
          Alerts past this number in an hour are not sent to this channel. They still show in the
          bell and in recent alerts.
        </Help>
        <Problem id="ch-rate-err" text={problems.rateLimit} />
      </div>
    </>
  )
}
