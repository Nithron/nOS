/**
 * Keep this address (pre-v1 found 131): opened at the new address after a
 * change took the old one, with the one-time token in the fragment (never
 * sent to a server or a log). No session: the new address has no sign-in
 * cookie. Public, so it says nothing but the address.
 */
import { useCallback, useEffect, useState, type ReactNode } from 'react'
import { Link } from 'react-router-dom'
import BrandHeader from '@/components/BrandHeader'
import { FailedIcon, NoticeIcon, OkIcon } from '@/components/icons'
import { Working } from '@/components/ui/pixel'
import { APIError } from '@/lib/nos-client'
import { keepWithToken } from '@/api/network'

type KeepState = 'confirming' | 'kept' | 'late' | 'other' | 'none' | 'unreached'

function outcome(err: unknown): KeepState {
  if (!(err instanceof APIError) || !err.status) return 'unreached'
  if (err.status === 410) return 'late'
  if (err.status === 404) return 'none'
  if (err.status === 403 || err.status === 400) return 'other'
  return 'unreached'
}

function Line({ icon, children }: { icon: ReactNode; children: ReactNode }) {
  return (
    <p className="flex items-start gap-2">
      {icon}
      <span>{children}</span>
    </p>
  )
}

const signInLink = (
  <Link to="/login" className="btn btn-line">
    Sign in
  </Link>
)

export default function NetworkKeep() {
  const host = window.location.hostname
  const [state, setState] = useState<KeepState>('confirming')

  const keep = useCallback(async () => {
    const token = window.location.hash.slice(1)
    if (!token) {
      // Opened without the link's token: there is nothing to keep with.
      setState('other')
      return
    }
    setState('confirming')
    try {
      await keepWithToken(token)
      setState('kept')
    } catch (err) {
      setState(outcome(err))
    }
  }, [])

  useEffect(() => {
    keep()
  }, [keep])

  const failed = <FailedIcon className="mt-0.5 h-4 w-4 shrink-0 text-status-failed" />
  return (
    <div className="flex min-h-screen w-full items-center justify-center overflow-y-auto">
      <main className="w-full max-w-md p-6 py-12">
        <div className="mb-8">
          <BrandHeader />
        </div>
        <h1 className="screen-title mb-6">Keep this address</h1>
        <div role="status" className="space-y-4">
          {state === 'confirming' && <Working>Keeping {host}</Working>}
          {state === 'kept' && (
            <>
              <Line icon={<OkIcon className="mt-0.5 h-4 w-4 shrink-0 text-status-ok" />}>
                Kept. nOS stays at <span className="font-mono">{host}</span>.
              </Line>
              <Link to="/login" className="btn btn-primary">
                Sign in
              </Link>
            </>
          )}
          {state === 'late' && (
            <Line icon={failed}>
              Too late. The previous settings are back, so nOS will stop answering here.
            </Line>
          )}
          {state === 'other' && (
            <>
              <Line icon={failed}>This link is not for the change that is waiting.</Line>
              {signInLink}
            </>
          )}
          {state === 'none' && (
            <>
              <Line icon={<NoticeIcon className="mt-0.5 h-4 w-4 shrink-0 text-ink" />}>
                No change is waiting to be kept.
              </Line>
              {signInLink}
            </>
          )}
          {state === 'unreached' && (
            <>
              <Line icon={failed}>Could not reach nOS.</Line>
              <button type="button" className="btn btn-line" onClick={keep}>
                Try again
              </button>
            </>
          )}
        </div>
      </main>
    </div>
  )
}
