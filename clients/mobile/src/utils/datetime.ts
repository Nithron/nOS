/**
 * Dates and times as the web interface shows them, in the mono face:
 * 2026-11-27 22:40, the device's own time, 24-hour (the identity's form;
 * a locale's "Nov 27, 2026, 10:40 PM" read as a US form in the app).
 * A value that is not a date shows as "-".
 */
type DateInput = string | number | Date | null | undefined;

function toDate(v: DateInput): Date | null {
  if (v === null || v === undefined || v === '') {
    return null;
  }
  const d = v instanceof Date ? v : new Date(v);
  return Number.isNaN(d.getTime()) ? null : d;
}

const two = (n: number) => String(n).padStart(2, '0');

function isoDate(d: Date): string {
  return `${d.getFullYear()}-${two(d.getMonth() + 1)}-${two(d.getDate())}`;
}

/** A date with its time, to the minute. */
export function formatDateTime(v: DateInput): string {
  const d = toDate(v);
  return d ? `${isoDate(d)} ${two(d.getHours())}:${two(d.getMinutes())}` : '-';
}

/** A date alone. */
export function formatDate(v: DateInput): string {
  const d = toDate(v);
  return d ? isoDate(d) : '-';
}
