import { describe, it, expect } from 'vitest'
import { fromHealth, fromStream } from '../use-system-vitals'

// The two shapes nosd sends (metrics_stream.go, system_health.go): the
// polling fallback read stream field names from the health answer, so the
// dashboard showed 0% CPU, 0 B and 0m whenever the stream was down.
describe('system vitals', () => {
  it('reads /v1/health/system', () => {
    const v = fromHealth({ cpu: 12.5, load1: 0.4, load5: 0.3, load15: 0.2, memory: { total: 8e9, used: 3e9 }, swap: { total: 2e9, used: 1e8 }, uptimeSec: 7200 })
    expect(v).toMatchObject({ cpuPct: 12.5, memUsed: 3e9, memTotal: 8e9, swapUsed: 1e8, swapTotal: 2e9, uptime: 7200, load1: 0.4 })
  })

  it('reads the metrics stream', () => {
    const v = fromStream({ cpu_pct: 40, mem_used: 1e9, mem_total: 4e9, swap_used: 0, swap_total: 1e9, uptime: 60, load_1: 1, load_5: 0.5, load_15: 0.25 })
    expect(v).toMatchObject({ cpuPct: 40, memUsed: 1e9, memTotal: 4e9, uptime: 60, load15: 0.25 })
  })
})
