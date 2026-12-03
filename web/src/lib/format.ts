// Null-safe number formatting helpers used across dashboard/health widgets
import { formatBytes as humanBytes } from '@/lib/utils'

export function toFixedSafe(n: number | null | undefined, d = 0, fallback = '0') {
  if (n === null || n === undefined || Number.isNaN(n)) return fallback
  const num = Number(n)
  if (!Number.isFinite(num)) return fallback
  return num.toFixed(d)
}

export function pctSafe(n: number | null | undefined, d = 0, fallback = 'N/A') {
  if (n === null || n === undefined || Number.isNaN(n)) return fallback
  const num = Number(n)
  if (!Number.isFinite(num)) return fallback
  return `${num.toFixed(d)}%`
}

export function bytesSafe(b: number | null | undefined, fallback = 'N/A') {
  if (b === null || b === undefined || Number.isNaN(b)) return fallback
  const num = Number(b)
  if (!Number.isFinite(num)) return fallback
  return humanBytes(num)
}



/**
 * A size in bytes, base 1024 ("0 B", "512 B", "4.5 GB", "1.2 TB"); "-" when
 * there is none. The one copy (pre-v1 issue 112: there were eleven, each a
 * little different).
 */
export function formatBytes(bytes: number | null | undefined): string {
  if (typeof bytes !== 'number' || !Number.isFinite(bytes) || bytes < 0) return '-'
  if (bytes === 0) return '0 B'
  const units = ['B', 'KB', 'MB', 'GB', 'TB', 'PB']
  let i = 0
  let v = bytes
  while (v >= 1024 && i < units.length - 1) {
    v /= 1024
    i++
  }
  return `${i === 0 ? v : parseFloat(v.toFixed(1))} ${units[i]}`
}

/** How long a machine has been up ("3d 4h 12m", "4h 12m", "12m"). */
export function formatUptime(seconds: number): string {
  const days = Math.floor(seconds / 86400)
  const hours = Math.floor((seconds % 86400) / 3600)
  const minutes = Math.floor((seconds % 3600) / 60)
  if (days > 0) return `${days}d ${hours}h ${minutes}m`
  if (hours > 0) return `${hours}h ${minutes}m`
  return `${minutes}m`
}
