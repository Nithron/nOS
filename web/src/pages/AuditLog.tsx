import { useState } from 'react'
import { DownloadIcon } from '@/components/icons'
import { PageHeader } from '@/components/ui/page-header'
import { Card } from '@/components/ui/card-enhanced'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import { StatusMark } from '@/components/ui/pixel'
import { toast } from '@/components/ui/toast'
import { formatDateTime } from '@/lib/datetime'
import { getErrorMessage } from '@/lib/nos-client'
import {
  auditApi,
  useAuditLog,
  useAuditSettings,
  useAuditVerify,
  viaWords,
  type AuditEntry,
} from '@/api/audit'

function target(e: AuditEntry): string {
  return Object.entries(e.target ?? {})
    .map(([k, v]) => `${k} ${v}`)
    .join(', ')
}

function save(blob: Blob, name: string) {
  const url = URL.createObjectURL(blob)
  const a = document.createElement('a')
  a.href = url
  a.download = name
  a.click()
  URL.revokeObjectURL(url)
}

/** The audit log: every change, sign-in, setup and recovery (D-10). */
export function AuditLog() {
  const [text, setText] = useState('')
  const [q, setQ] = useState('')
  const log = useAuditLog(q)
  const verify = useAuditVerify()
  const settings = useAuditSettings()
  const [days, setDays] = useState('')
  const entries = log.data?.pages.flatMap((p) => p.entries) ?? []

  const exportAs = async (format: 'csv' | 'jsonl') => {
    try {
      const stamp = new Date().toISOString().slice(0, 19).replace(/[-:T]/g, '')
      save(await auditApi.export(format, q), `nos-audit-${stamp}.${format}`)
    } catch (e) {
      toast.error(getErrorMessage(e))
    }
  }

  const saveRetention = () => {
    const n = Number(days)
    settings.save.mutate(n, {
      onSuccess: () => {
        toast.success(`Kept for ${n} days`)
        setDays('')
      },
      onError: (e) => toast.error(getErrorMessage(e)),
    })
  }

  return (
    <div className="space-y-6">
      <PageHeader
        title="Audit log"
        description="Every change, sign-in, setup and recovery on this nOS, and who made it"
        actions={
          <div className="flex gap-2">
            <Button variant="outline" onClick={() => exportAs('csv')}>
              <DownloadIcon className="mr-2 h-4 w-4" aria-hidden />
              Export CSV
            </Button>
            <Button variant="outline" onClick={() => exportAs('jsonl')}>
              <DownloadIcon className="mr-2 h-4 w-4" aria-hidden />
              Export JSON
            </Button>
          </div>
        }
      />

      <Card>
        <div className="flex flex-wrap items-center justify-between gap-4">
          <div className="text-sm">
            {verify.data ? (
              verify.data.ok ? (
                <StatusMark state="ok">{`The log is whole: ${verify.data.entries} entries, each chained to the one before.`}</StatusMark>
              ) : (
                <StatusMark state="failed">
                  {`The log was changed at entry ${verify.data.broken?.seq}: ${verify.data.broken?.reason}.`}
                </StatusMark>
              )
            ) : verify.isLoading ? (
              <StatusMark state="running">Checking the log</StatusMark>
            ) : null}
          </div>
          <form
            className="flex items-end gap-2"
            onSubmit={(e) => {
              e.preventDefault()
              saveRetention()
            }}
          >
            <div className="space-y-1">
              <Label htmlFor="audit-days">Keep for (days)</Label>
              <Input
                id="audit-days"
                inputMode="numeric"
                className="w-28 font-mono"
                placeholder={String(settings.data?.retention_days ?? 365)}
                value={days}
                onChange={(e) => setDays(e.target.value.replace(/\D/g, ''))}
              />
            </div>
            <Button type="submit" variant="outline" disabled={!days || settings.save.isPending}>
              Save
            </Button>
          </form>
        </div>
      </Card>

      <Card
        isLoading={log.isLoading}
        error={log.error ? getErrorMessage(log.error) : null}
        onRetry={() => log.refetch()}
      >
        <form
          className="mb-4 flex gap-2"
          onSubmit={(e) => {
            e.preventDefault()
            setQ(text.trim())
          }}
        >
          <Input
            aria-label="Search the log"
            placeholder="A user, an action, an address"
            value={text}
            onChange={(e) => setText(e.target.value)}
          />
          <Button type="submit" variant="outline">
            Search
          </Button>
        </form>
        {entries.length === 0 && !log.isLoading ? (
          <p className="text-sm text-muted-foreground">{q ? 'Nothing matches.' : 'Nothing yet.'}</p>
        ) : (
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>When</TableHead>
                <TableHead>Who</TableHead>
                <TableHead>What</TableHead>
                <TableHead>Result</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {entries.map((e) => (
                <TableRow key={e.seq}>
                  <TableCell className="whitespace-nowrap font-mono text-xs">
                    {formatDateTime(e.time)}
                  </TableCell>
                  <TableCell className="text-sm">
                    <div>{e.actor.username || 'Nobody signed in'}</div>
                    <div className="text-xs text-muted-foreground">
                      {viaWords(e.actor.via)}
                      {e.actor.ip ? ` · ${e.actor.ip}` : ''}
                    </div>
                  </TableCell>
                  <TableCell className="text-sm">
                    <div className="font-mono text-xs">{e.action}</div>
                    {target(e) || e.detail ? (
                      <div className="text-xs text-muted-foreground">
                        {[target(e), e.detail].filter(Boolean).join(' · ')}
                      </div>
                    ) : null}
                  </TableCell>
                  <TableCell className="text-sm">
                    {e.outcome === 'ok' ? (
                      <span className="font-mono text-xs text-muted-foreground">{e.status}</span>
                    ) : (
                      <StatusMark state="failed">{`Failed (${e.status})`}</StatusMark>
                    )}
                  </TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        )}
        {log.hasNextPage ? (
          <div className="mt-4">
            <Button
              variant="outline"
              onClick={() => log.fetchNextPage()}
              disabled={log.isFetchingNextPage}
            >
              {log.isFetchingNextPage ? 'Loading' : 'Older entries'}
            </Button>
          </div>
        ) : null}
      </Card>
    </div>
  )
}

export default AuditLog
