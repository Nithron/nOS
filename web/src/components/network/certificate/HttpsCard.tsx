/**
 * The HTTPS card on Settings > Network (pre-v1 F-12, drawn by the site
 * session): the method, the name, the service, and the certificate's
 * state; Change opens the certificate's settings alone, Try again asks
 * again with the saved ones.
 */
import { useEffect, useRef, useState, type ReactNode } from 'react'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import http from '@/lib/nos-client'
import { Card } from '@/components/ui/card-enhanced'
import { Mark } from '@/components/ui/pixel'
import {
  Dialog,
  DialogContent,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { useConfigureHTTPS, useRetryHTTPS, useTestHTTPS } from '@/api/net'
import type { HTTPSConfig } from '@/api/net.types'
import { formatDate } from '@/lib/datetime'
import { getErrorMessage } from '@/lib/nos-client'
import {
  cardState,
  certProblems,
  certRequest,
  formFromConfig,
  methodLabel,
  newCertForm,
  type CertForm,
} from './certModel'
import { CertificateFields } from './CertificateFields'

const POLL = 5000

function Row({ term, children }: { term: string; children: ReactNode }) {
  return (
    <div className="grid gap-1 py-2 sm:grid-cols-[10rem_minmax(0,1fr)] sm:gap-4">
      <dt className="text-sm text-muted-foreground">{term}</dt>
      <dd className="min-w-0 text-sm">{children}</dd>
    </div>
  )
}

function Reason({ text }: { text: string }) {
  const [all, setAll] = useState(false)
  return (
    <span className="mt-1 block">
      <span
        className={`font-mono text-xs text-muted-foreground [overflow-wrap:anywhere] ${all ? 'block' : 'line-clamp-2'}`}
      >
        {text}
      </span>
      {!all && text.length > 140 && (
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

function ChangeDialog({
  config,
  open,
  onClose,
}: {
  config: HTTPSConfig | undefined
  open: boolean
  onClose: () => void
}) {
  const [form, setForm] = useState<CertForm>(newCertForm())
  const [tried, setTried] = useState(false)
  const configure = useConfigureHTTPS()
  useEffect(() => {
    if (!open) return
    setForm(config && config.mode !== 'self_signed' ? formFromConfig(config) : newCertForm())
    setTried(false)
    configure.reset()
  }, [open]) // eslint-disable-line react-hooks/exhaustive-deps
  const editing = !!config && config.mode !== 'self_signed'
  const problems = certProblems(form, editing)
  const ready = Object.keys(problems).length === 0
  const busy = configure.isPending
  const save = async () => {
    setTried(true)
    if (!ready || busy) return
    try {
      await configure.mutateAsync(certRequest(form))
      onClose()
    } catch {
      // shown below
    }
  }
  const block = (e: Event) => busy && e.preventDefault()
  return (
    <Dialog open={open} onOpenChange={(o) => !o && !busy && onClose()}>
      <DialogContent
        className="flex max-h-[90dvh] max-w-lg flex-col [&>*]:min-w-0"
        onEscapeKeyDown={block}
        onPointerDownOutside={block}
        onInteractOutside={block}
      >
        <DialogHeader>
          <DialogTitle>HTTPS certificate</DialogTitle>
        </DialogHeader>
        <div className="-mx-6 min-h-0 flex-1 overflow-y-auto px-6 py-1">
          <CertificateFields form={form} set={setForm} problems={tried ? problems : {}} />
        </div>
        {configure.isError && (
          <div
            role="alert"
            className="flex items-start gap-2 border border-status-failed p-3 text-sm"
          >
            <Mark state="failed" className="mt-0.5 shrink-0" />
            <div className="min-w-0">
              <p>The certificate was not asked for.</p>
              <p className="mt-1 font-mono text-muted-foreground [overflow-wrap:anywhere]">
                {getErrorMessage(configure.error)}
              </p>
            </div>
          </div>
        )}
        <DialogFooter>
          <button
            type="button"
            className="btn btn-line"
            aria-disabled={busy}
            onClick={() => !busy && onClose()}
          >
            Cancel
          </button>
          <button
            type="button"
            className="btn btn-primary"
            aria-disabled={busy || (tried && !ready)}
            onClick={save}
          >
            {busy ? 'Saving' : 'Save'}
          </button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}

export function HttpsCard() {
  const qc = useQueryClient()
  const q = useQuery<HTTPSConfig>({
    queryKey: ['https', 'config'],
    queryFn: () => http.get('/v1/net/https/config'),
    refetchInterval: (query) => (query.state.data?.status === 'pending' ? POLL : 60_000),
  })
  const test = useTestHTTPS()
  const retry = useRetryHTTPS()
  const [changing, setChanging] = useState(false)
  const c = q.data
  const st = cardState(c)
  // Say the change from pending once.
  const prev = useRef(st.kind)
  const [said, setSaid] = useState('')
  useEffect(() => {
    if (prev.current === 'pending' && st.kind !== 'pending')
      setSaid(st.kind === 'failed' ? 'No certificate.' : 'The certificate is there.')
    prev.current = st.kind
  }, [st.kind])

  const tryAgain = (
    <button
      type="button"
      className="btn btn-line mt-2"
      disabled={retry.isPending}
      onClick={() => retry.mutate()}
    >
      Try again
    </button>
  )
  const status = (() => {
    switch (st.kind) {
      case 'pending':
        return (
          <>
            <span className="block">Getting the certificate.</span>
            <span className="block text-muted-foreground">This takes a minute or two.</span>
          </>
        )
      case 'active':
        return (
          <>
            <span className="flex items-start gap-2">
              <Mark state={st.staging ? 'warning' : 'ok'} className="mt-0.5 shrink-0" />
              <span>
                Valid until{' '}
                <span className="font-mono">{st.until ? formatDate(st.until) : 'unknown'}</span>.
                {st.staging && ' A staging certificate: browsers do not trust it.'}
              </span>
            </span>
            {st.renewsFrom && (
              <span className="mt-1 block text-muted-foreground">
                Renews 30 days before it ends, from{' '}
                <span className="font-mono">{formatDate(st.renewsFrom)}</span>.
              </span>
            )}
          </>
        )
      case 'renewal-failed':
        return (
          <>
            <span className="flex items-start gap-2">
              <Mark state="warning" className="mt-0.5 shrink-0" />
              <span>
                Renewal failed. Valid until{' '}
                <span className="font-mono">{st.until ? formatDate(st.until) : 'unknown'}</span>.
              </span>
            </span>
            <Reason text={st.error} />
            {tryAgain}
          </>
        )
      case 'failed':
        return (
          <>
            <span className="flex items-start gap-2">
              <Mark state="failed" className="mt-0.5 shrink-0" />
              <span>No certificate.</span>
            </span>
            {st.error && <Reason text={st.error} />}
            {tryAgain}
          </>
        )
      default:
        return <span>The self-signed certificate of this NAS, for the local network.</span>
    }
  })()

  return (
    <Card
      title="HTTPS"
      description="The certificate of the web interface"
      actions={
        <div className="flex flex-wrap gap-2">
          {(st.kind === 'active' || st.kind === 'renewal-failed') && (
            <button
              type="button"
              className="btn btn-line"
              disabled={test.isPending}
              onClick={() =>
                test.mutate(undefined, {
                  onSettled: () => qc.invalidateQueries({ queryKey: ['https'] }),
                })
              }
            >
              Test HTTPS
            </button>
          )}
          <button type="button" className="btn btn-line" onClick={() => setChanging(true)}>
            Change
          </button>
        </div>
      }
    >
      <span className="sr-only" aria-live="polite">
        {said}
      </span>
      {q.isError && !c ? (
        <div role="alert" className="flex items-start gap-2 text-sm">
          <Mark state="failed" className="mt-0.5 shrink-0" />
          <div className="min-w-0">
            <p>The HTTPS settings could not be loaded.</p>
            <p className="mt-1 font-mono text-muted-foreground">{getErrorMessage(q.error)}</p>
            <button type="button" className="btn btn-line mt-2" onClick={() => q.refetch()}>
              Try again
            </button>
          </div>
        </div>
      ) : !c ? (
        <p className="text-sm text-muted-foreground">Reading the HTTPS settings.</p>
      ) : (
        <dl className="divide-y divide-hairline">
          <Row term="Method">{methodLabel(c)}</Row>
          {c.domain && (
            <Row term="Domain">
              <span className="font-mono">{c.domain}</span>
            </Row>
          )}
          {c.mode !== 'self_signed' && (
            <Row term="Service">
              {c.directory === 'staging' ? "Let's Encrypt staging" : "Let's Encrypt"}
            </Row>
          )}
          <Row term="Status">{status}</Row>
        </dl>
      )}
      {test.isSuccess && (
        <p className="mt-2 flex items-center gap-2 text-sm" aria-live="polite">
          <Mark state="ok" />
          The site answers with a valid certificate.
        </p>
      )}
      {test.isError && (
        <p className="mt-2 flex items-start gap-2 text-sm" role="alert">
          <Mark state="failed" className="mt-0.5 shrink-0" />
          <span className="min-w-0">
            The test failed.{' '}
            <span className="font-mono text-muted-foreground [overflow-wrap:anywhere]">
              {getErrorMessage(test.error)}
            </span>
          </span>
        </p>
      )}
      <ChangeDialog config={c} open={changing} onClose={() => setChanging(false)} />
    </Card>
  )
}
