/**
 * The channel dialog's model (pre-v1 F-11): a form per kind, read from a
 * saved channel and written back. A saved secret is never a value in the
 * form: it is kept (sent as ***), replaced, or removed (sent empty).
 */
import type { NotificationChannel } from '@/api/monitor.types'

export type Kind = 'email' | 'webhook' | 'ntfy'
export type Security = 'tls' | 'starttls' | 'none'

export type Secret =
  | { state: 'new'; value: string } // a new channel, or a secret not set yet
  | { state: 'set' } // saved; kept as it is
  | { state: 'replace'; value: string }
  | { state: 'removed' }

export interface Header {
  name: string
  value: Secret
}

export interface Form {
  kind: Kind
  name: string
  enabled: boolean
  email: {
    host: string
    security: Security
    port: string
    portTyped: boolean
    user: string
    password: Secret
    from: string
    to: string[]
    subject: string
  }
  webhook: { url: string; secret: Secret; headers: Header[] }
  ntfy: {
    server: string
    topic: string
    priority: number
    signin: 'none' | 'user' | 'token'
    user: string
    password: Secret
    token: Secret
  }
  quiet: { on: boolean; from: string; to: string }
  rateLimit: string
}

const MASK = '***'
const fresh = (): Secret => ({ state: 'new', value: '' })
const saved = (v: unknown): Secret =>
  typeof v === 'string' && v !== '' ? { state: 'set' } : fresh()

export const NTFY_PRIORITIES = [
  { value: 1, label: 'Min' },
  { value: 2, label: 'Low' },
  { value: 3, label: 'Default' },
  { value: 4, label: 'High' },
  { value: 5, label: 'Max' },
] as const

export const defaultPort = (s: Security): string =>
  s === 'tls' ? '465' : s === 'starttls' ? '587' : '25'

export function isLoopbackHost(host: string): boolean {
  const h = host
    .trim()
    .toLowerCase()
    .replace(/^\[|\]$/g, '')
  return h === 'localhost' || h === '::1' || /^127\.\d+\.\d+\.\d+$/.test(h)
}

/** A password may go to the mail server: with TLS, or to this machine. */
export const passwordAllowed = (e: Form['email']): boolean =>
  e.security !== 'none' || isLoopbackHost(e.host)

/** An http:// address that is not this machine. */
export function unencrypted(url: string): boolean {
  const m = /^http:\/\/([^/:?#]+|\[[^\]]+\])/i.exec(url.trim())
  return !!m && !isLoopbackHost(m[1])
}

export function newForm(kind: Kind): Form {
  return {
    kind,
    name: '',
    enabled: true,
    email: {
      host: '',
      security: 'starttls',
      port: '587',
      portTyped: false,
      user: '',
      password: fresh(),
      from: '',
      to: [''],
      subject: '',
    },
    webhook: { url: '', secret: fresh(), headers: [] },
    ntfy: {
      server: '',
      topic: '',
      priority: 3,
      signin: 'none',
      user: '',
      password: fresh(),
      token: fresh(),
    },
    quiet: { on: false, from: '22:00', to: '07:00' },
    rateLimit: '',
  }
}

/** A saved channel as the form shows it. */
export function formFromChannel(ch: NotificationChannel): Form {
  const f = newForm(ch.type)
  const c = ch.config ?? {}
  f.name = ch.name
  f.enabled = ch.enabled
  if (ch.type === 'email') {
    const security: Security =
      c.security === 'tls' || c.security === 'starttls' || c.security === 'none'
        ? c.security
        : c.use_tls || c.smtp_port === 465
          ? 'tls'
          : c.use_starttls || c.smtp_port === 587
            ? 'starttls'
            : 'none'
    f.email = {
      host: c.smtp_host ?? '',
      security,
      port: c.smtp_port ? String(c.smtp_port) : defaultPort(security),
      portTyped: true,
      user: c.smtp_user ?? '',
      password: saved(c.smtp_password),
      from: c.from ?? '',
      to: Array.isArray(c.to) && c.to.length > 0 ? [...c.to] : [''],
      subject: c.subject ?? '',
    }
  } else if (ch.type === 'webhook') {
    f.webhook = {
      url: c.url ?? '',
      secret: saved(c.secret),
      headers: Object.entries((c.headers ?? {}) as Record<string, string>).map(([name, v]) => ({
        name,
        value: saved(v),
      })),
    }
  } else {
    f.ntfy = {
      server: c.server_url ?? '',
      topic: c.topic ?? '',
      priority: Number(c.priority) >= 1 && Number(c.priority) <= 5 ? Number(c.priority) : 3,
      signin: c.token ? 'token' : c.username ? 'user' : 'none',
      user: c.username ?? '',
      password: saved(c.password),
      token: saved(c.token),
    }
  }
  if (ch.quiet_hours?.enabled)
    f.quiet = { on: true, from: ch.quiet_hours.start_time, to: ch.quiet_hours.end_time }
  f.rateLimit = ch.rate_limit ? String(ch.rate_limit) : ''
  return f
}

/** How a secret goes to the API: *** keeps it, empty removes it. */
function secretValue(s: Secret): string | undefined {
  switch (s.state) {
    case 'set':
      return MASK
    case 'removed':
      return ''
    default:
      return s.value === '' ? undefined : s.value
  }
}

const put = (o: Record<string, unknown>, k: string, v: unknown) => {
  if (v !== undefined && v !== '') o[k] = v
}

/** The channel the API gets. editing: secrets left as they are send ***. */
export function toChannel(f: Form): Partial<NotificationChannel> {
  const config: Record<string, unknown> = {}
  if (f.kind === 'email') {
    const e = f.email
    put(config, 'smtp_host', e.host.trim())
    config.smtp_port = Number(e.port) || Number(defaultPort(e.security))
    config.security = e.security
    if (passwordAllowed(e)) {
      put(config, 'smtp_user', e.user.trim())
      const pw = secretValue(e.password)
      if (pw !== undefined) config.smtp_password = pw
    } else if (e.password.state !== 'new') {
      config.smtp_password = '' // no password without encryption
    }
    put(config, 'from', e.from.trim())
    config.to = e.to.map((t) => t.trim()).filter(Boolean)
    put(config, 'subject', e.subject.trim())
  } else if (f.kind === 'webhook') {
    const w = f.webhook
    put(config, 'url', w.url.trim())
    config.method = 'POST'
    const s = secretValue(w.secret)
    if (s !== undefined) config.secret = s
    const headers: Record<string, string> = {}
    for (const h of w.headers) {
      const v = secretValue(h.value)
      if (h.name.trim() && v) headers[h.name.trim()] = v
    }
    if (Object.keys(headers).length > 0) config.headers = headers
  } else {
    const n = f.ntfy
    put(config, 'server_url', n.server.trim())
    put(config, 'topic', n.topic.trim())
    config.priority = n.priority
    if (n.signin === 'user') {
      put(config, 'username', n.user.trim())
      const pw = secretValue(n.password)
      if (pw !== undefined) config.password = pw
    } else if (n.password.state !== 'new') config.password = ''
    if (n.signin === 'token') {
      const t = secretValue(n.token)
      if (t !== undefined) config.token = t
    } else if (n.token.state !== 'new') config.token = ''
  }
  return {
    name: f.name.trim(),
    type: f.kind,
    enabled: f.enabled,
    config,
    rate_limit: Number(f.rateLimit) > 0 ? Number(f.rateLimit) : 0,
    quiet_hours: f.quiet.on
      ? { enabled: true, start_time: f.quiet.from, end_time: f.quiet.to, weekends: false }
      : undefined,
  }
}

const URL_RE = /^https?:\/\/\S+$/i
const MAIL_RE = /^[^\s@]+@[^\s@]+$/

/** What the form still needs, by field. */
export function formProblems(f: Form): Record<string, string> {
  const p: Record<string, string> = {}
  if (!f.name.trim()) p.name = 'The name is needed.'
  if (f.kind === 'email') {
    const e = f.email
    if (!e.host.trim()) p.host = 'The mail server is needed.'
    const port = Number(e.port)
    if (!Number.isInteger(port) || port < 1 || port > 65535)
      p.port = 'The port must be from 1 to 65535.'
    if (!MAIL_RE.test(e.from.trim())) p.from = 'The sender must be an email address.'
    const to = e.to.map((t) => t.trim()).filter(Boolean)
    if (to.length === 0) p.to = 'At least one address is needed.'
    else if (to.some((t) => !MAIL_RE.test(t))) p.to = 'Each address must be an email address.'
  } else if (f.kind === 'webhook') {
    if (!URL_RE.test(f.webhook.url.trim()))
      p.url = 'The address must start with https:// or http://.'
    if (f.webhook.headers.some((h) => !/^[A-Za-z0-9-]+$/.test(h.name.trim())))
      p.headers = 'A header name is letters, digits and "-".'
  } else {
    if (!URL_RE.test(f.ntfy.server.trim()))
      p.server = 'The server must start with https:// or http://.'
    if (!/^[A-Za-z0-9_-]{1,64}$/.test(f.ntfy.topic.trim()))
      p.topic = 'The topic is letters, digits, "-" and "_".'
  }
  if (f.quiet.on && !(/^\d\d:\d\d$/.test(f.quiet.from) && /^\d\d:\d\d$/.test(f.quiet.to)))
    p.quiet = 'Both times are needed.'
  if (f.rateLimit !== '' && !(Number.isInteger(Number(f.rateLimit)) && Number(f.rateLimit) >= 1))
    p.rateLimit = 'At most per hour must be a whole number from 1.'
  return p
}
