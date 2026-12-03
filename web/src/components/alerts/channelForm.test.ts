import { describe, expect, it } from 'vitest'
import { formFromChannel, formProblems, newForm, toChannel, unencrypted } from './channelForm'
import type { NotificationChannel } from '@/api/monitor.types'

const saved = (over: Partial<NotificationChannel>): NotificationChannel => ({
  id: 'c1',
  name: 'Mail',
  type: 'email',
  enabled: true,
  config: {},
  created_at: '',
  updated_at: '',
  ...over,
})

describe('the channel form', () => {
  it('sends a kept secret as ***, a removed one empty, a new one as typed', () => {
    const f = formFromChannel(
      saved({
        config: {
          smtp_host: 'mail.example.com',
          smtp_port: 587,
          smtp_user: 'nas',
          smtp_password: '***',
          from: 'nas@example.com',
          to: ['alex@example.com'],
        },
      }),
    )
    expect(f.email.security).toBe('starttls')
    expect(toChannel(f).config?.smtp_password).toBe('***')
    f.email.password = { state: 'removed' }
    expect(toChannel(f).config?.smtp_password).toBe('')
    f.email.password = { state: 'replace', value: 'new-pw' }
    expect(toChannel(f).config?.smtp_password).toBe('new-pw')
  })

  it('sends no password without encryption to another machine', () => {
    const f = newForm('email')
    Object.assign(f.email, {
      host: 'mail.example.com',
      security: 'none',
      user: 'nas',
      password: { state: 'new', value: 'pw' },
    })
    const c = toChannel(f).config!
    expect(c.smtp_user).toBeUndefined()
    expect(c.smtp_password).toBeUndefined()
    f.email.host = '127.0.0.1'
    expect(toChannel(f).config!.smtp_password).toBe('pw')
  })

  it('keeps webhook headers write-only and drops removed ones', () => {
    const f = formFromChannel(
      saved({
        type: 'webhook',
        config: {
          url: 'https://hooks.example.com/nos',
          secret: '***',
          headers: { Authorization: '***' },
        },
      }),
    )
    f.webhook.headers.push({ name: 'X-Env', value: { state: 'new', value: 'prod' } })
    expect(toChannel(f).config).toMatchObject({
      secret: '***',
      headers: { Authorization: '***', 'X-Env': 'prod' },
    })
    f.webhook.headers[0].value = { state: 'removed' }
    expect(toChannel(f).config?.headers).toEqual({ 'X-Env': 'prod' })
  })

  it('names what is missing, and an unencrypted address', () => {
    expect(Object.keys(formProblems(newForm('email'))).sort()).toEqual([
      'from',
      'host',
      'name',
      'to',
    ])
    const n = newForm('ntfy')
    n.name = 'Phone'
    n.ntfy.server = 'https://ntfy.example.com'
    n.ntfy.topic = 'nas alerts'
    expect(formProblems(n)).toEqual({ topic: 'The topic is letters, digits, "-" and "_".' })
    expect(unencrypted('http://hooks.example.com/x')).toBe(true)
    expect(unencrypted('http://127.0.0.1:8099/x')).toBe(false)
    expect(unencrypted('https://hooks.example.com/x')).toBe(false)
  })

  it('reads ntfy sign-in and quiet hours', () => {
    const f = formFromChannel(
      saved({
        type: 'ntfy',
        config: {
          server_url: 'https://ntfy.example.com',
          topic: 'nas-alerts',
          token: '***',
          priority: 4,
        },
        quiet_hours: { enabled: true, start_time: '22:00', end_time: '07:00', weekends: false },
        rate_limit: 6,
      }),
    )
    expect(f.ntfy.signin).toBe('token')
    expect(f.quiet).toEqual({ on: true, from: '22:00', to: '07:00' })
    const c = toChannel(f)
    expect(c.config).toMatchObject({ token: '***', priority: 4 })
    expect(c.rate_limit).toBe(6)
  })
})
