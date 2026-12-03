import { describe, expect, it } from 'vitest'
import { isIPv4, isIPv4WithPrefix, keepPageURL, minutesSeconds, newConfirmToken } from './network'

describe('network helpers (pre-v1 found 131)', () => {
  it('takes an IPv4 address with a prefix of 1 to 32', () => {
    expect(isIPv4WithPrefix('192.168.1.50/24')).toBe(true)
    expect(isIPv4WithPrefix('10.0.0.1/32')).toBe(true)
    for (const bad of [
      '192.168.1.50',
      '192.168.1.50/0',
      '192.168.1.50/33',
      '256.1.1.1/24',
      '1.2.3/24',
      '1.2.3.4/24/1',
      ' 1.2.3.4/24',
    ]) {
      expect(isIPv4WithPrefix(bad), bad).toBe(false)
    }
    expect(isIPv4('9.9.9.9')).toBe(true)
    expect(isIPv4('9.9.9.09')).toBe(false)
  })

  it('writes the time left as m:ss', () => {
    expect(minutesSeconds(90)).toBe('1:30')
    expect(minutesSeconds(71.2)).toBe('1:12')
    expect(minutesSeconds(5)).toBe('0:05')
    expect(minutesSeconds(-3)).toBe('0:00')
  })

  it('makes a token the server takes, and a keep link at the new address', () => {
    const t = newConfirmToken()
    expect(t).toMatch(/^[A-Za-z0-9_-]{32,128}$/)
    expect(newConfirmToken()).not.toBe(t)
    const url = keepPageURL('192.168.1.60/24', t)
    expect(url).toBe(
      `${window.location.protocol}//192.168.1.60${window.location.port ? `:${window.location.port}` : ''}/network/keep#${t}`,
    )
  })
})
