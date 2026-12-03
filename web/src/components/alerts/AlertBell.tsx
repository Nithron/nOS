/**
 * The bell (pre-v1 F-11, drawn by the site session): the open alerts, the
 * most severe first. A new one changes the count and is said once in a
 * polite live region; nothing pops up.
 */
import { useEffect, useRef, useState } from 'react'
import { Link } from 'react-router-dom'
import { useQuery } from '@tanstack/react-query'
import * as DialogPrimitive from '@radix-ui/react-dialog'
import { AlertsIcon } from '@/components/icons'
import { Mark } from '@/components/ui/pixel'
import { monitorApi } from '@/api/monitor'
import { formatDateTime } from '@/lib/datetime'
import { getErrorMessage } from '@/lib/nos-client'
import { ago, alertLink, bellLabel, severityMark, type ActiveAlert } from './alertsModel'

const SHOWN = 8

function AlertRow({ a, onGo }: { a: ActiveAlert; onGo: () => void }) {
  const { state, word } = severityMark(a.severity)
  const to = alertLink(a)
  const body = (
    <>
      <p className="flex items-start gap-2 text-sm">
        <Mark state={state} className="mt-0.5 shrink-0" />
        <span>
          <span className="font-[560]">{word}</span> <span>{a.title}</span>
        </span>
      </p>
      {a.detail && <p className="mt-1 line-clamp-2 text-sm text-muted-foreground">{a.detail}</p>}
      <p className="mt-1 text-xs">
        <span className="text-muted-foreground">since </span>
        <span className="font-mono">{formatDateTime(a.since)}</span>
        <span className="text-muted-foreground">, {ago(a.since)}</span>
      </p>
    </>
  )
  return (
    <li>
      {to ? (
        <Link
          to={to}
          onClick={onGo}
          className="block px-1 py-3 hover:bg-ink/[.06] focus-visible:outline focus-visible:outline-2 focus-visible:outline-ink"
        >
          {body}
        </Link>
      ) : (
        <div className="px-1 py-3">{body}</div>
      )}
    </li>
  )
}

export function AlertBell() {
  const [open, setOpen] = useState(false)
  const q = useQuery({
    queryKey: ['monitor', 'alerts', 'active'],
    queryFn: monitorApi.alerts.active,
    refetchInterval: 30_000,
  })
  const list = q.data?.alerts ?? []
  // Say each new alert once.
  const seen = useRef<Set<string> | null>(null)
  const [said, setSaid] = useState('')
  useEffect(() => {
    if (!q.data) return
    const keys = new Set(list.map((a) => a.kind + '\u0000' + a.key))
    if (seen.current) {
      const fresh = list.find((a) => !seen.current!.has(a.kind + '\u0000' + a.key))
      if (fresh) setSaid(`New alert: ${fresh.title}`)
    }
    seen.current = keys
  }, [q.data]) // eslint-disable-line react-hooks/exhaustive-deps

  const close = () => setOpen(false)
  return (
    <>
      <span className="sr-only" aria-live="polite">
        {said}
      </span>
      <DialogPrimitive.Root open={open} onOpenChange={setOpen}>
        <DialogPrimitive.Trigger
          className="relative p-2 text-ink-2 hover:bg-ink/[.09] hover:text-ink"
          aria-label={bellLabel(list)}
        >
          <AlertsIcon className="h-4 w-4" />
          {list.length > 0 && (
            <span className="absolute -right-1 -top-1 flex h-4 min-w-4 items-center justify-center bg-ink px-1 font-mono text-[10px] leading-none text-page">
              {list.length}
            </span>
          )}
        </DialogPrimitive.Trigger>
        <DialogPrimitive.Portal>
          <DialogPrimitive.Overlay className="fixed inset-0 z-50" />
          <DialogPrimitive.Content
            aria-describedby={undefined}
            className="fixed inset-x-0 top-14 z-50 max-h-[80dvh] overflow-auto border border-edge bg-page p-4 focus:outline-none sm:inset-x-auto sm:right-4 sm:w-[380px]"
          >
            <div className="mb-2 flex items-baseline justify-between gap-3">
              <DialogPrimitive.Title className="font-[560]">
                Open alerts
                {q.data ? <span className="ml-2 font-mono text-sm">{list.length}</span> : null}
              </DialogPrimitive.Title>
              <Link
                to="/settings/notifications"
                onClick={close}
                className="text-sm underline decoration-ink-2 underline-offset-4 hover:decoration-ink"
              >
                Notification settings
              </Link>
            </div>
            {q.isError && !q.data ? (
              <div role="alert" className="flex items-start gap-2 text-sm">
                <Mark state="failed" className="mt-0.5 shrink-0" />
                <div className="min-w-0">
                  <p>Alerts could not be loaded.</p>
                  <p className="mt-1 font-mono text-muted-foreground [overflow-wrap:anywhere]">
                    {getErrorMessage(q.error)}
                  </p>
                  <button type="button" className="btn btn-line mt-2" onClick={() => q.refetch()}>
                    Try again
                  </button>
                </div>
              </div>
            ) : !q.data ? (
              <p className="text-sm text-muted-foreground">Reading the alerts.</p>
            ) : list.length === 0 ? (
              <p className="flex items-center gap-2 text-sm">
                <Mark state="ok" />
                No open alerts.
              </p>
            ) : (
              <>
                <ul className="divide-y divide-hairline border-y border-hairline">
                  {list.slice(0, SHOWN).map((a) => (
                    <AlertRow key={a.kind + a.key} a={a} onGo={close} />
                  ))}
                </ul>
                {list.length > SHOWN && (
                  <Link
                    to="/settings/notifications#recent"
                    onClick={close}
                    className="mt-2 inline-block text-sm underline decoration-ink-2 underline-offset-4 hover:decoration-ink"
                  >
                    Show all {list.length}
                  </Link>
                )}
              </>
            )}
          </DialogPrimitive.Content>
        </DialogPrimitive.Portal>
      </DialogPrimitive.Root>
    </>
  )
}
