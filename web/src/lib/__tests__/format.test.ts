import { describe, it, expect } from 'vitest'
import { formatBytes, formatUptime } from '../format'

// pre-v1 issue 112: eleven copies of formatBytes and four of formatUptime,
// each a little different; now one of each.
describe('formatBytes', () => {
  it('reads like a size', () => {
    expect(formatBytes(0)).toBe('0 B')
    expect(formatBytes(512)).toBe('512 B')
    expect(formatBytes(1536)).toBe('1.5 KB')
    expect(formatBytes(1024 ** 3)).toBe('1 GB')
    expect(formatBytes(4.83e9)).toBe('4.5 GB')
    expect(formatBytes(1024 ** 6)).toBe('1024 PB')
  })
  it('says nothing for no value', () => {
    expect(formatBytes(undefined)).toBe('-')
    expect(formatBytes(NaN)).toBe('-')
    expect(formatBytes(-1)).toBe('-')
  })
})

describe('formatUptime', () => {
  it('reads like an uptime', () => {
    expect(formatUptime(59)).toBe('0m')
    expect(formatUptime(3 * 3600 + 120)).toBe('3h 2m')
    expect(formatUptime(2 * 86400 + 3600)).toBe('2d 1h 0m')
  })
})
