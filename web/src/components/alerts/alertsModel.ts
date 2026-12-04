/**
 * Alerts and notifications (pre-v1 F-11): what nOS watches, where each
 * alert is acted on, a channel's where and last result. Marks stand for
 * states only: an open alert's severity, a resolution, a channel's send.
 */
import type { MarkState } from '@/components/ui/pixel'
import type { NotificationChannel } from '@/api/monitor.types'

export type Severity = 'info' | 'warning' | 'critical'

export interface ActiveAlert {
  kind: string
  key: string
  severity: Severity
  title: string
  detail?: string
  since: string
  updated: string
}

export interface AlertSettings {
  off?: string[]
  space_warning: number
  space_critical: number
  signin_failures: number
  signin_window_minutes: number
}

export const DEFAULT_SETTINGS: AlertSettings = {
  off: [],
  space_warning: 85,
  space_critical: 95,
  signin_failures: 10,
  signin_window_minutes: 15,
}

/** The seven kinds, in the order the page lists them. */
export const KINDS = [
  { kind: 'disk.smart', name: 'A disk is failing.', severity: 'Critical' },
  { kind: 'pool.degraded', name: 'A pool is degraded.', severity: 'Critical or warning' },
  { kind: 'pool.scrub', name: 'A scrub found errors.', severity: 'Critical' },
  { kind: 'pool.space', name: 'A pool is filling up.', severity: 'Warning or critical' },
  { kind: 'update.failed', name: 'An update failed.', severity: 'Critical' },
  { kind: 'backup.failed', name: 'A backup, copy or restore failed.', severity: 'Critical' },
  { kind: 'signin.failed', name: 'Sign-ins are failing.', severity: 'Warning' },
] as const

/** An open alert's mark and word. */
export function severityMark(s: Severity): { state: MarkState; word: string } {
  if (s === 'critical') return { state: 'failed', word: 'Critical' }
  if (s === 'warning') return { state: 'warning', word: 'Warning' }
  return { state: 'notice', word: 'Notice' }
}

/** Where an alert is acted on, when a route exists. */
export function alertLink(a: Pick<ActiveAlert, 'kind' | 'key'>): string | null {
  switch (a.kind) {
    case 'disk.smart':
      return '/health/disk'
    case 'pool.degraded':
    case 'pool.scrub':
    case 'pool.space':
      return `/storage/${encodeURIComponent(a.key)}`
    case 'update.failed':
      return '/settings/updates'
    case 'backup.failed':
      if (a.key.startsWith('schedule:')) return '/backup/schedules'
      if (a.key.startsWith('destination:')) return '/backup/remote'
      return '/backup/snapshots'
  }
  return null
}

/** "Alerts: 2 open, 1 critical", or "Alerts: none open". */
export function bellLabel(open: ActiveAlert[]): string {
  if (open.length === 0) return 'Alerts: none open'
  const critical = open.filter((a) => a.severity === 'critical').length
  return `Alerts: ${open.length} open${critical > 0 ? `, ${critical} critical` : ''}`
}

/** "3 h ago", for an age in the muted tone after an absolute time. */
export function ago(since: string, now: Date = new Date()): string {
  const s = Math.max(0, Math.round((now.getTime() - new Date(since).getTime()) / 1000))
  if (s < 60) return 'just now'
  if (s < 3600) return `${Math.floor(s / 60)} min ago`
  if (s < 86400) return `${Math.floor(s / 3600)} h ago`
  return `${Math.floor(s / 86400)} d ago`
}

/** "after 3 h": how long a resolved alert was open. */
export function openFor(from: string, to: string): string {
  return ago(from, new Date(to)).replace(' ago', '').replace('just now', 'under a minute')
}

const host = (u: string) => u.replace(/^[a-z]+:\/\//i, '').replace(/\/+$/, '')

/** What a channel is and where, without any secret. */
export function channelWhere(ch: Pick<NotificationChannel, 'type' | 'config'>): string {
  const c = ch.config ?? {}
  if (ch.type === 'email') return `email to ${(c.to ?? []).join(', ')}`
  if (ch.type === 'webhook') return `webhook ${c.url ?? ''}`
  return `ntfy ${host(String(c.server_url ?? ''))}/${c.topic ?? ''}`
}

export type LastResult =
  | { kind: 'none' }
  | { kind: 'sent'; at: string }
  | { kind: 'failed'; at: string; error: string }

/** A channel's last send: nOS records when it was used and its last error. */
export function lastResult(ch: Pick<NotificationChannel, 'last_used' | 'last_error'>): LastResult {
  if (!ch.last_used) return { kind: 'none' }
  if (ch.last_error) return { kind: 'failed', at: ch.last_used, error: ch.last_error }
  return { kind: 'sent', at: ch.last_used }
}

/** Problems with the settings, by field; empty when they can be saved. */
export function settingsProblems(s: AlertSettings): Partial<Record<keyof AlertSettings, string>> {
  const out: Partial<Record<keyof AlertSettings, string>> = {}
  const whole = (n: number) => Number.isInteger(n)
  if (!whole(s.space_warning) || s.space_warning < 50 || s.space_warning > 99)
    out.space_warning = 'The warning share must be from 50 to 99 %.'
  if (!whole(s.space_critical) || s.space_critical > 100 || s.space_critical <= s.space_warning)
    out.space_critical = 'The critical share must be above the warning share, at most 100 %.'
  if (!whole(s.signin_failures) || s.signin_failures < 3 || s.signin_failures > 1000)
    out.signin_failures = 'The failed sign-ins must be from 3 to 1000.'
  if (
    !whole(s.signin_window_minutes) ||
    s.signin_window_minutes < 1 ||
    s.signin_window_minutes > 1440
  )
    out.signin_window_minutes = 'The minutes must be from 1 to 1440.'
  return out
}

/** The webhook body of an opened alert, as nOS sends it. */
export const SAMPLE_BODY = `{"title":"Disk sdb is failing","body":"SMART says /dev/sdb (WD Red) is failing. Copy what is on it elsewhere and replace it.","severity":"critical","timestamp":"2026-12-03T19:02:00Z","rule_name":"Disk sdb is failing","metric":"disk.smart","value":0,"threshold":0,"state":"firing","hostname":"nas","labels":{"kind":"disk.smart","key":"/dev/sdb"}}`
