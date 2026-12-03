/**
 * What a change of address looks like while it waits (pre-v1 found 131):
 * the banner at the top of the page while nOS still answers here, and the
 * panel in place of the cards when it doesn't.
 */
import { useEffect, useRef, type ReactNode } from 'react'
import { NoticeIcon, OpenExternalIcon, WarningIcon } from '@/components/icons'
import { Button, buttonVariants } from '@/components/ui/button'
import { Working } from '@/components/ui/pixel'
import { addressURL, bareAddress, keepPageURL, minutesSeconds } from '@/api/network'
import { useSecondsLeft, type ChangeState } from './useNetworkChange'

/** m:ss in the mono face, not announced each second. */
function TimeLeft({ revertAt }: { revertAt: number }) {
  const left = useSecondsLeft(revertAt)
  return (
    <span aria-live="off" className="font-mono tabular-nums">
      {minutesSeconds(left)}
    </span>
  )
}

interface BannerProps {
  children: ReactNode
  actions?: ReactNode
}

/** The provisional mark, a sentence, actions at the right (like the firewall's). */
function Banner({ children, actions }: BannerProps) {
  return (
    <div className="flex flex-wrap items-center justify-between gap-x-6 gap-y-3 border border-rule p-4">
      <p role="status" className="flex min-w-0 items-start gap-2">
        <WarningIcon className="mt-0.5 h-4 w-4 shrink-0 text-status-warning" />
        <span>{children}</span>
      </p>
      {actions && <div className="flex flex-wrap gap-2">{actions}</div>}
    </div>
  )
}

/** The page is keeping the change it just made. */
export function KeepingBanner({ iface }: { iface: string }) {
  return (
    <Banner>
      The change to <span className="font-mono">{iface}</span> is being kept.
    </Banner>
  )
}

interface WaitingBannerProps {
  iface: string
  revertAt: number
  canAct: boolean
  busy: boolean
  onKeep: () => void
  onRevert: () => void
}

/** A change waits and this page didn't make it (or was reloaded). */
export function WaitingBanner({
  iface,
  revertAt,
  canAct,
  busy,
  onKeep,
  onRevert,
}: WaitingBannerProps) {
  return (
    <Banner
      actions={
        canAct && (
          <>
            <Button size="sm" onClick={onKeep} disabled={busy}>
              Keep
            </Button>
            <Button size="sm" variant="outline" onClick={onRevert} disabled={busy}>
              Revert now
            </Button>
          </>
        )
      }
    >
      The change to <span className="font-mono">{iface}</span> waits to be kept.{' '}
      <TimeLeft revertAt={revertAt} /> left, then the previous settings come back.
    </Banner>
  )
}

/** The page's own state while nOS doesn't answer here. */
function Waiting() {
  return (
    <p>
      <Working className="text-sm">Waiting for nOS here</Working>
    </p>
  )
}

/** Focus on the panel's heading when it appears, so it is read first. */
function useFocusHeading() {
  const ref = useRef<HTMLHeadingElement>(null)
  useEffect(() => {
    ref.current?.focus()
  }, [])
  return ref
}

function MovedPanel({ state }: { state: Extract<ChangeState, { kind: 'moved' }> }) {
  const heading = useFocusHeading()
  const left = useSecondsLeft(state.revertAt)
  if (!state.address) {
    // DHCP, and nOS didn't say which address it got.
    return (
      <section role="alert" className="space-y-3 border border-rule p-6">
        <h2 ref={heading} tabIndex={-1} className="text-lg font-[560] outline-none">
          nOS asked your network for a new address
        </h2>
        <p>
          Find it on your router or on nOS&apos;s own screen, open it and sign in. The page there
          offers Keep. If nobody keeps it within <TimeLeft revertAt={state.revertAt} />, the
          previous settings come back.
        </p>
        <Waiting />
      </section>
    )
  }
  const url = addressURL(state.address)
  return (
    <section role="alert" className="space-y-4 border border-rule p-6">
      <h2 ref={heading} tabIndex={-1} className="text-lg font-[560] outline-none">
        nOS is now at{' '}
        <a
          href={url}
          className="font-mono underline decoration-ink-2 underline-offset-4 hover:decoration-ink"
        >
          {url}
        </a>
      </h2>
      {left > 0 ? (
        <p>
          Open it within <TimeLeft revertAt={state.revertAt} /> to keep this address. Otherwise the
          previous settings come back and this page works again.
        </p>
      ) : (
        <p>
          The time is up. If the change was kept there, use that address from now on. Otherwise the
          previous settings come back in a moment and this page works again.
        </p>
      )}
      {left > 0 && (
        <a
          href={keepPageURL(state.address, state.token)}
          target="_blank"
          rel="noopener noreferrer"
          className={buttonVariants()}
        >
          Open the new address
          <OpenExternalIcon className="ml-2 h-4 w-4" />
        </a>
      )}
      <Waiting />
      <p className="flex items-start gap-2 text-sm text-muted-foreground">
        <NoticeIcon className="mt-0.5 h-4 w-4 shrink-0 text-ink" />
        <span>
          Your browser will probably warn about the certificate there, because nOS signs its own.
          Continue past the warning.
        </span>
      </p>
    </section>
  )
}

function BackNotice({ address }: { address?: string }) {
  const heading = useFocusHeading()
  return (
    <section role="status" className="flex items-start gap-2 border border-rule p-4">
      <NoticeIcon className="mt-0.5 h-4 w-4 shrink-0 text-ink" />
      <h2 ref={heading} tabIndex={-1} className="outline-none">
        The previous settings are back.
        {address && (
          <>
            {' '}
            nOS is at <span className="font-mono">{addressURL(bareAddress(address))}</span> again.
          </>
        )}
      </h2>
    </section>
  )
}

/** The panel for a change that took the page's address, or the notice once it is back. */
export function ChangePanel({ state }: { state: ChangeState }) {
  if (state.kind === 'moved') return <MovedPanel state={state} />
  if (state.kind === 'back') return <BackNotice address={state.address} />
  return null
}
