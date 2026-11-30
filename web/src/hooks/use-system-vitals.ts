// Shared hook for real-time system vitals used by Dashboard and Monitoring
import { useEffect, useRef, useState } from 'react'
import { openSSE } from '@/lib/nos-client'
import { useQuery } from '@tanstack/react-query'
import http from '@/lib/nos-client'

export interface SystemVitals {
  cpuPct: number
  memUsed: number
  memTotal: number
  swapUsed: number
  swapTotal: number
  uptime: number
  load1: number
  load5: number
  load15: number
  timestamp: number
}

// One sample of /v1/metrics/stream (nosd metrics_stream.go systemVitals).
export function fromStream(d: any): SystemVitals {
  return {
    cpuPct: Number(d.cpu_pct ?? 0),
    memUsed: Number(d.mem_used ?? 0),
    memTotal: Number(d.mem_total ?? 0),
    swapUsed: Number(d.swap_used ?? 0),
    swapTotal: Number(d.swap_total ?? 0),
    uptime: Number(d.uptime ?? 0),
    load1: Number(d.load_1 ?? 0),
    load5: Number(d.load_5 ?? 0),
    load15: Number(d.load_15 ?? 0),
    timestamp: Date.now(),
  }
}

// /v1/health/system (nosd system_health.go SystemHealthResponse). The
// fallback read cpuPct, memUsed and uptime, which this answer doesn't have,
// so the dashboard showed 0% CPU, 0 B and 0m whenever the stream was down.
export function fromHealth(d: any): SystemVitals {
  return {
    cpuPct: Number(d.cpu ?? 0),
    memUsed: Number(d.memory?.used ?? 0),
    memTotal: Number(d.memory?.total ?? 0),
    swapUsed: Number(d.swap?.used ?? 0),
    swapTotal: Number(d.swap?.total ?? 0),
    uptime: Number(d.uptimeSec ?? 0),
    load1: Number(d.load1 ?? 0),
    load5: Number(d.load5 ?? 0),
    load15: Number(d.load15 ?? 0),
    timestamp: Date.now(),
  }
}

// System vitals for the Dashboard and Monitoring: the live stream, and while
// it is down (before it opens, or while EventSource reconnects after nosd
// restarts) a poll of /v1/health/system every 5 s. It used to probe the
// stream with a second connection on every mount and, after any stream
// error, poll for good.
export function useSystemVitals() {
  const [vitals, setVitals] = useState<SystemVitals | null>(null)
  const [streamUp, setStreamUp] = useState(false)
  const [error, setError] = useState<Error | null>(null)
  const sseRef = useRef<EventSource | null>(null)

  useEffect(() => {
    let es: EventSource
    try {
      es = openSSE('/v1/metrics/stream')
    } catch {
      return
    }
    sseRef.current = es
    es.onopen = () => {
      setStreamUp(true)
      setError(null)
    }
    es.onmessage = (event) => {
      try {
        setVitals(fromStream(JSON.parse(event.data)))
      } catch {
        // a malformed sample: keep the last one
      }
    }
    es.onerror = () => setStreamUp(false) // EventSource retries by itself
    return () => {
      es.close()
      sseRef.current = null
    }
  }, [])

  const { data: polled, error: pollError } = useQuery({
    queryKey: ['system', 'vitals'],
    queryFn: () => http.get<any>('/v1/health/system'),
    enabled: !streamUp,
    refetchInterval: 5000,
    staleTime: 2000,
  })

  useEffect(() => {
    if (!streamUp && polled) setVitals(fromHealth(polled))
  }, [streamUp, polled])

  useEffect(() => {
    if (!streamUp && pollError) setError(pollError as Error)
  }, [streamUp, pollError])

  return { vitals, isLoading: vitals === null && !error, error, isSSE: streamUp }
}

// Format helpers
export function formatUptime(seconds: number): string {
  const days = Math.floor(seconds / 86400)
  const hours = Math.floor((seconds % 86400) / 3600)
  const minutes = Math.floor((seconds % 3600) / 60)
  
  if (days > 0) {
    return `${days}d ${hours}h ${minutes}m`
  } else if (hours > 0) {
    return `${hours}h ${minutes}m`
  } else {
    return `${minutes}m`
  }
}

export function formatBytes(bytes: number): string {
  const units = ['B', 'KB', 'MB', 'GB', 'TB']
  let value = bytes
  let unitIndex = 0
  
  while (value >= 1024 && unitIndex < units.length - 1) {
    value /= 1024
    unitIndex++
  }
  
  return `${value.toFixed(1)} ${units[unitIndex]}`
}
