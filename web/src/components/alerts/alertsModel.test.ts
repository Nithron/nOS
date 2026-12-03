import { describe, expect, it } from 'vitest'
import {
  ago,
  alertLink,
  bellLabel,
  channelWhere,
  DEFAULT_SETTINGS,
  lastResult,
  openFor,
  settingsProblems,
  type ActiveAlert,
} from './alertsModel'

const alert = (over: Partial<ActiveAlert>): ActiveAlert => ({
  kind: 'disk.smart',
  key: '/dev/sdb',
  severity: 'critical',
  title: 'Disk sdb is failing',
  since: '2026-12-03T19:02:00Z',
  updated: '2026-12-03T19:02:00Z',
  ...over,
})

describe('the bell', () => {
  it('says how many are open and how many critical', () => {
    expect(bellLabel([])).toBe('Alerts: none open')
    expect(bellLabel([alert({}), alert({ severity: 'warning' })])).toBe(
      'Alerts: 2 open, 1 critical',
    )
    expect(bellLabel([alert({ severity: 'warning' })])).toBe('Alerts: 1 open')
  })

  it('links each alert to where it is acted on', () => {
    expect(alertLink(alert({}))).toBe('/health/disk')
    expect(alertLink(alert({ kind: 'pool.space', key: 'a1b2' }))).toBe('/storage/a1b2')
    expect(alertLink(alert({ kind: 'backup.failed', key: 'schedule:s1' }))).toBe(
      '/backup/schedules',
    )
    expect(alertLink(alert({ kind: 'backup.failed', key: 'destination:d1' }))).toBe(
      '/backup/remote',
    )
    expect(alertLink(alert({ kind: 'signin.failed', key: '203.0.113.9' }))).toBeNull()
  })

  it('says ages short', () => {
    const now = new Date('2026-12-03T22:02:00Z')
    expect(ago('2026-12-03T19:02:00Z', now)).toBe('3 h ago')
    expect(ago('2026-12-03T22:01:30Z', now)).toBe('just now')
    expect(openFor('2026-12-03T19:02:00Z', '2026-12-03T22:02:00Z')).toBe('3 h')
  })
})

describe('channels', () => {
  it('says where without a secret', () => {
    expect(
      channelWhere({ type: 'email', config: { to: ['alex@example.com'], smtp_password: '***' } }),
    ).toBe('email to alex@example.com')
    expect(
      channelWhere({
        type: 'ntfy',
        config: { server_url: 'https://ntfy.example.com/', topic: 'nas-alerts' },
      }),
    ).toBe('ntfy ntfy.example.com/nas-alerts')
  })

  it('reads the last result', () => {
    expect(lastResult({})).toEqual({ kind: 'none' })
    expect(lastResult({ last_used: 't', last_error: 'dial tcp: refused' })).toEqual({
      kind: 'failed',
      at: 't',
      error: 'dial tcp: refused',
    })
    expect(lastResult({ last_used: 't' })).toEqual({ kind: 'sent', at: 't' })
  })
})

describe('what nOS watches', () => {
  it('checks the numbers', () => {
    expect(settingsProblems(DEFAULT_SETTINGS)).toEqual({})
    expect(Object.keys(settingsProblems({ ...DEFAULT_SETTINGS, space_warning: 96 }))).toEqual([
      'space_critical',
    ])
    expect(
      Object.keys(
        settingsProblems({ ...DEFAULT_SETTINGS, signin_failures: 1, signin_window_minutes: 0 }),
      ),
    ).toEqual(['signin_failures', 'signin_window_minutes'])
  })
})
