/**
 * Recent alerts (pre-v1 F-11, drawn by the site session): what opened and
 * what was resolved, newest first.
 */
import { useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { Card } from '@/components/ui/card-enhanced'
import { Mark } from '@/components/ui/pixel'
import { monitorApi } from '@/api/monitor'
import type { AlertEvent } from '@/api/monitor.types'
import { formatDateTime } from '@/lib/datetime'
import { openFor, severityMark, type Severity } from './alertsModel'
import { Reading, Unread } from './CardState'

const PAGE = 20

function Row({ ev }: { ev: AlertEvent }) {
  const resolved = ev.state !== 'firing'
  const at = resolved && ev.cleared_at ? ev.cleared_at : ev.fired_at
  const mark = resolved
    ? { state: 'ok' as const, word: 'Resolved' }
    : severityMark(ev.severity as Severity)
  return (
    <li className="grid gap-x-4 gap-y-1 py-3 sm:grid-cols-[13rem_minmax(0,1fr)]">
      <span className="font-mono text-sm tabular-nums">{formatDateTime(at)}</span>
      <div className="min-w-0">
        <p className="flex items-start gap-2 text-sm">
          <Mark state={mark.state} className="mt-0.5 shrink-0" />
          <span>
            <span className="font-[560]">{mark.word}</span> {ev.rule_name}
            {resolved && ev.cleared_at && (
              <span className="text-muted-foreground">
                , after {openFor(ev.fired_at, ev.cleared_at)}
              </span>
            )}
          </span>
        </p>
        {ev.message && <p className="mt-1 text-sm text-muted-foreground">{ev.message}</p>}
      </div>
    </li>
  )
}

export function RecentAlertsCard() {
  const [limit, setLimit] = useState(PAGE)
  const q = useQuery({
    queryKey: ['monitor', 'alerts', 'events', limit],
    queryFn: () => monitorApi.alerts.events.list(limit),
    placeholderData: (prev) => prev,
  })
  const list = q.data?.events ?? []
  return (
    <section id="recent" className="scroll-mt-6">
      <Card title="Recent alerts">
        {q.isError && !q.data ? (
          <Unread
            sentence="Recent alerts could not be loaded."
            error={q.error}
            retry={() => q.refetch()}
          />
        ) : !q.data ? (
          <Reading what="the recent alerts" />
        ) : list.length === 0 ? (
          <p className="text-sm">No alert has opened yet.</p>
        ) : (
          <>
            <ul className="divide-y divide-hairline">
              {list.map((ev) => (
                <Row key={ev.id} ev={ev} />
              ))}
            </ul>
            {list.length >= limit && (
              <button
                type="button"
                className="btn btn-line mt-3"
                onClick={() => setLimit((l) => l + PAGE)}
                disabled={q.isFetching}
              >
                Show 20 more
              </button>
            )}
          </>
        )}
      </Card>
    </section>
  )
}
