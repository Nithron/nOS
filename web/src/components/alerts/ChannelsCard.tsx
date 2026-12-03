/**
 * The channels (pre-v1 F-11, drawn by the site session): each with what
 * and where (no secret), on or off, its last result, a test, edit, delete.
 */
import { useState } from 'react'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { AddIcon, DeleteIcon, EditIcon, SendTestIcon } from '@/components/icons'
import { Card } from '@/components/ui/card-enhanced'
import { Button } from '@/components/ui/button'
import { Switch } from '@/components/ui/switch'
import { Mark } from '@/components/ui/pixel'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { toast } from '@/components/ui/toast'
import { monitorApi } from '@/api/monitor'
import type { NotificationChannel } from '@/api/monitor.types'
import { formatDateTime } from '@/lib/datetime'
import { getErrorMessage } from '@/lib/nos-client'
import { channelWhere, lastResult } from './alertsModel'
import { ChannelDialog } from './ChannelDialog'
import { Reading, Unread } from './CardState'

const KEY = ['monitor', 'alerts', 'channels'] as const

type TestState =
  | { kind: 'sending' }
  | { kind: 'sent'; at: string }
  | { kind: 'failed'; at: string; error: string }

function ErrorText({ text }: { text: string }) {
  const [all, setAll] = useState(false)
  return (
    <span className="block">
      <span
        className={`font-mono text-xs text-muted-foreground [overflow-wrap:anywhere] ${all ? 'block' : 'line-clamp-2'}`}
      >
        {text}
      </span>
      {!all && text.length > 120 && (
        <button
          type="button"
          className="text-xs underline decoration-ink-2 underline-offset-4"
          onClick={() => setAll(true)}
        >
          Show all
        </button>
      )}
    </span>
  )
}

/** An address breaks only after "@" or ".", never inside a word. */
function Address({ text }: { text: string }) {
  const parts = text.split(/(?<=[@.])/)
  return (
    <span className="inline-block max-w-full align-top [overflow-wrap:normal] [word-break:keep-all]">
      {parts.map((p, i) => (
        <span key={i}>
          {p}
          {i < parts.length - 1 && <wbr />}
        </span>
      ))}
    </span>
  )
}

/** Where a channel sends: email addresses as unbreakable pieces, broken
 * only after ", "; other addresses anywhere. */
function WhereText({ ch }: { ch: NotificationChannel }) {
  if (ch.type !== 'email')
    return <p className="font-mono text-xs [overflow-wrap:anywhere]">{channelWhere(ch)}</p>
  const to: string[] = (ch.config?.to ?? []).filter(Boolean)
  return (
    <p className="font-mono text-xs [word-break:keep-all]">
      email to{' '}
      {to.map((a, i) => (
        <span key={a + i}>
          <Address text={a} />
          {i < to.length - 1 && ', '}
        </span>
      ))}
    </p>
  )
}

function Result({ ch, test }: { ch: NotificationChannel; test?: TestState }) {
  if (test?.kind === 'sending') return <span className="text-sm">Sending a test</span>
  if (test?.kind === 'sent')
    return (
      <span className="flex items-start gap-2 text-sm" aria-live="polite">
        <Mark state="ok" className="mt-0.5 shrink-0" />
        <span>
          Test sent <span className="font-mono">{formatDateTime(test.at)}</span>. Check that it
          arrived.
        </span>
      </span>
    )
  if (test?.kind === 'failed')
    return (
      <span className="flex items-start gap-2 text-sm" aria-live="polite">
        <Mark state="failed" className="mt-0.5 shrink-0" />
        <span className="min-w-0">
          Test failed <span className="font-mono">{formatDateTime(test.at)}</span>
          <ErrorText text={test.error} />
        </span>
      </span>
    )
  const r = lastResult(ch)
  if (r.kind === 'none') return <span className="text-sm text-muted-foreground">Not used yet</span>
  return (
    <span className="flex items-start gap-2 text-sm">
      <Mark state={r.kind === 'sent' ? 'ok' : 'failed'} className="mt-0.5 shrink-0" />
      <span className="min-w-0">
        {r.kind === 'sent' ? 'Sent' : 'Failed'}{' '}
        <span className="font-mono">{formatDateTime(r.at)}</span>
        {r.kind === 'failed' && <ErrorText text={r.error} />}
      </span>
    </span>
  )
}

export function ChannelsCard() {
  const qc = useQueryClient()
  const q = useQuery({ queryKey: KEY, queryFn: monitorApi.alerts.channels.list })
  const [editing, setEditing] = useState<NotificationChannel | 'new' | null>(null)
  const [deleting, setDeleting] = useState<NotificationChannel | null>(null)
  const [tests, setTests] = useState<Record<string, TestState>>({})
  const refresh = () => qc.invalidateQueries({ queryKey: KEY })
  const list = [...(q.data?.channels ?? [])].sort((a, b) => a.name.localeCompare(b.name))

  const toggle = async (ch: NotificationChannel) => {
    try {
      await monitorApi.alerts.channels.update(ch.id, { ...ch, enabled: !ch.enabled })
      refresh()
    } catch (e) {
      toast.error(getErrorMessage(e))
    }
  }
  const test = async (ch: NotificationChannel) => {
    setTests((t) => ({ ...t, [ch.id]: { kind: 'sending' } }))
    const at = new Date().toISOString()
    try {
      const r = await monitorApi.alerts.channels.test(ch.id)
      setTests((t) => ({
        ...t,
        [ch.id]: r.success ? { kind: 'sent', at } : { kind: 'failed', at, error: r.error ?? '' },
      }))
    } catch (e) {
      setTests((t) => ({ ...t, [ch.id]: { kind: 'failed', at, error: getErrorMessage(e) } }))
    }
  }
  const remove = async (ch: NotificationChannel) => {
    setDeleting(null)
    try {
      await monitorApi.alerts.channels.delete(ch.id)
      refresh()
    } catch (e) {
      toast.error(getErrorMessage(e))
    }
  }
  // A real send after a test replaces the test's line.
  const testOf = (ch: NotificationChannel) => {
    const t = tests[ch.id]
    if (t && t.kind !== 'sending' && ch.last_used && ch.last_used > t.at) return undefined
    return t
  }

  const actions = (ch: NotificationChannel) => (
    <div className="flex flex-wrap items-center justify-end gap-1">
      <Button
        variant="ghost"
        size="sm"
        onClick={() => test(ch)}
        disabled={tests[ch.id]?.kind === 'sending'}
      >
        <SendTestIcon className="mr-1 h-4 w-4" aria-hidden />
        Send test
      </Button>
      <Button variant="ghost" size="sm" onClick={() => setEditing(ch)}>
        <EditIcon className="mr-1 h-4 w-4" aria-hidden />
        Edit<span className="sr-only"> {ch.name}</span>
      </Button>
      <Button variant="ghost" size="sm" onClick={() => setDeleting(ch)}>
        <DeleteIcon className="mr-1 h-4 w-4 text-ink" aria-hidden />
        Delete<span className="sr-only"> {ch.name}</span>
      </Button>
    </div>
  )
  const quiet = (ch: NotificationChannel) =>
    ch.quiet_hours?.enabled ? (
      <span className="block text-xs text-muted-foreground">
        Quiet {ch.quiet_hours.start_time} to {ch.quiet_hours.end_time}
      </span>
    ) : null

  return (
    <Card
      title="Channels"
      description="Every channel gets every alert, when it opens and when it is resolved."
      actions={
        <Button size="sm" onClick={() => setEditing('new')}>
          <AddIcon className="mr-2 h-4 w-4" aria-hidden />
          Add channel
        </Button>
      }
    >
      {q.isError && !q.data ? (
        <Unread
          sentence="The channels could not be loaded."
          error={q.error}
          retry={() => q.refetch()}
        />
      ) : !q.data ? (
        <Reading what="the channels" />
      ) : list.length === 0 ? (
        <p className="text-sm">No channel yet. Until one is added, alerts show only in the bell.</p>
      ) : (
        <ul className="divide-y divide-hairline">
          {list.map((ch) => (
            <li
              key={ch.id}
              className="grid gap-2 py-3 sm:grid-cols-[minmax(0,1.2fr)_minmax(0,1.4fr)_auto] sm:items-start sm:gap-4"
            >
              <div className="min-w-0">
                <p className="font-medium">{ch.name}</p>
                <WhereText ch={ch} />
                {quiet(ch)}
              </div>
              <div className="min-w-0">
                <Result ch={ch} test={testOf(ch)} />
              </div>
              <div className="flex flex-wrap items-center justify-between gap-2 sm:flex-col sm:items-end">
                <Switch
                  aria-label={`Channel ${ch.name}`}
                  checked={ch.enabled}
                  onCheckedChange={() => toggle(ch)}
                />
                {actions(ch)}
              </div>
            </li>
          ))}
        </ul>
      )}

      <ChannelDialog editing={editing} onClose={() => setEditing(null)} onSaved={refresh} />
      <Dialog open={!!deleting} onOpenChange={(o) => !o && setDeleting(null)}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>Delete {deleting?.name}?</DialogTitle>
            <DialogDescription>Alerts stop going there.</DialogDescription>
          </DialogHeader>
          <DialogFooter>
            <button type="button" className="btn btn-line" onClick={() => setDeleting(null)}>
              Cancel
            </button>
            <button
              type="button"
              className="btn btn-primary"
              onClick={() => deleting && remove(deleting)}
            >
              Delete
            </button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </Card>
  )
}
