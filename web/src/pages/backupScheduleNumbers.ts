/**
 * The schedule form's numbers (pre-v1 issue 107: a cleared field became NaN,
 * which the field showed as 0 and the request sent as null).
 */
import type { RetentionPolicy, ScheduleFrequency } from '@/api/backup.types'

/** What a number field shows: the number, or nothing while it is empty. */
export function shown(n: number | undefined): number | '' {
  return typeof n === 'number' && Number.isFinite(n) ? n : ''
}

/** The field's text as a number; NaN when it is empty. */
export function readNumber(text: string): number {
  return text.trim() === '' ? NaN : Number(text)
}

const whole = (n: number | undefined, lo: number, hi: number) =>
  typeof n === 'number' && Number.isInteger(n) && n >= lo && n <= hi

/** Why the numbers can't be saved, or null when they can. */
export function scheduleNumbersError(f: ScheduleFrequency, r: RetentionPolicy): string | null {
  const needs: Array<[boolean, string]> = []
  if (f.type === 'hourly') needs.push([whole(f.minute, 0, 59), 'The minute of the hour is a whole number from 0 to 59.'])
  if (f.type === 'daily' || f.type === 'weekly' || f.type === 'monthly') {
    needs.push([whole(f.hour, 0, 23), 'The hour is a whole number from 0 to 23.'])
    needs.push([whole(f.minute, 0, 59), 'The minute is a whole number from 0 to 59.'])
  }
  if (f.type === 'weekly') needs.push([whole(f.weekday ?? 0, 0, 6), 'Choose the day of the week.'])
  if (f.type === 'monthly') needs.push([whole(f.day, 1, 31), 'The day of the month is a whole number from 1 to 31.'])
  if (f.type === 'cron') needs.push([!!f.cron?.trim(), 'Write the cron expression.'])
  const keep: Array<[keyof RetentionPolicy, string]> = [
    ['min_keep', 'at least'], ['days', 'daily'], ['weeks', 'weekly'], ['months', 'monthly'], ['years', 'yearly'],
  ]
  for (const [k, words] of keep) needs.push([whole(r[k], 0, 10000), `The number of ${words} snapshots to keep is a whole number, 0 or more.`])
  return needs.find(([ok]) => !ok)?.[1] ?? null
}
