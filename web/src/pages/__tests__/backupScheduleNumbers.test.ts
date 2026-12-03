import { describe, it, expect } from 'vitest'
import { readNumber, scheduleNumbersError, shown } from '../backupScheduleNumbers'

const keep = { min_keep: 3, days: 7, weeks: 4, months: 6, years: 1 }

// pre-v1 issue 107: a cleared field became NaN, showed as 0 and was sent as null.
describe('schedule numbers', () => {
  it('shows a cleared field as empty, not 0', () => {
    expect(readNumber('')).toBeNaN()
    expect(shown(readNumber(''))).toBe('')
    expect(shown(readNumber('5'))).toBe(5)
  })

  it('refuses a cleared or out-of-range number, and says which', () => {
    expect(scheduleNumbersError({ type: 'daily', hour: NaN, minute: 0 }, keep)).toMatch(/hour/)
    expect(scheduleNumbersError({ type: 'daily', hour: 2, minute: 75 }, keep)).toMatch(/minute/)
    expect(scheduleNumbersError({ type: 'monthly', hour: 2, minute: 0, day: 0 }, keep)).toMatch(/day of the month/)
    expect(scheduleNumbersError({ type: 'daily', hour: 2, minute: 0 }, { ...keep, weeks: NaN })).toMatch(/weekly/)
    expect(scheduleNumbersError({ type: 'cron', cron: ' ' }, keep)).toMatch(/cron/)
  })

  it('takes a complete schedule', () => {
    expect(scheduleNumbersError({ type: 'weekly', hour: 2, minute: 0, weekday: 0 }, keep)).toBeNull()
    expect(scheduleNumbersError({ type: 'hourly', minute: 15 }, keep)).toBeNull()
    expect(JSON.stringify({ n: readNumber('') })).toBe('{"n":null}') // what used to be sent
  })
})
