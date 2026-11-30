/** Wails rejects with the Go error's text, not an Error. */
export function errorText(err: unknown, fallback: string): string {
  if (err instanceof Error) return err.message;
  if (typeof err === 'string' && err) return err;
  return fallback;
}

export function formatBytes(bytes: number): string {
  if (!bytes) return '0 B';
  const k = 1024;
  const sizes = ['B', 'KB', 'MB', 'GB', 'TB'];
  const i = Math.min(Math.floor(Math.log(bytes) / Math.log(k)), sizes.length - 1);
  return parseFloat((bytes / Math.pow(k, i)).toFixed(1)) + ' ' + sizes[i];
}

/** Recent times relative, older ones as a date, in the reader's locale. */
export function formatTime(dateStr: string): string {
  const date = new Date(dateStr);
  const diff = Date.now() - date.getTime();
  const rel = new Intl.RelativeTimeFormat(undefined, { numeric: 'auto' });
  if (diff < 60_000) return rel.format(0, 'second');
  if (diff < 3_600_000) return rel.format(-Math.floor(diff / 60_000), 'minute');
  if (diff < 86_400_000) return rel.format(-Math.floor(diff / 3_600_000), 'hour');
  return new Intl.DateTimeFormat(undefined, { dateStyle: 'medium', timeStyle: 'short' }).format(date);
}

/** "1 file", "3 files". */
export function count(n: number, one: string, many: string): string {
  return `${n} ${n === 1 ? one : many}`;
}
