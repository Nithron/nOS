/**
 * One change of an interface, from Apply until it is kept or the previous
 * settings are back (pre-v1 found 131). After Apply the page keeps the
 * change itself when it still reaches nOS; when it doesn't (the address it
 * used is gone) it says where nOS is now, and keeps trying here in case it
 * comes back, which is what happens when nobody keeps the change in time.
 */
import { useCallback, useEffect, useRef, useState } from 'react'
import { useQueryClient } from '@tanstack/react-query'
import { APIError } from '@/lib/nos-client'
import {
  bareAddress,
  changeInterface,
  keepChange,
  listInterfaces,
  networkKeys,
  newConfirmToken,
  type InterfaceChange,
} from '@/api/network'

/** How long nOS waits for a change to be kept (the agent's countdown). */
const KEEP_WINDOW_MS = 90_000
const RETRY_MS = 3_000

export type ChangeState =
  | { kind: 'idle' }
  | { kind: 'applying'; iface: string }
  /** nOS answered: the page keeps the change. */
  | { kind: 'keeping'; iface: string; revertAt: number }
  /** nOS no longer answers here. address: where it is now, if known. */
  | {
      kind: 'moved'
      iface: string
      revertAt: number
      address?: string
      token: string
      dhcp: boolean
    }
  /** The time ran out and nOS answers here again: the previous settings are back. */
  | { kind: 'back'; iface: string; address?: string }
  | { kind: 'failed'; iface: string; message: string }

export interface KeptInfo {
  iface: string
  address?: string
}

/** No answer at all: the request didn't reach nOS or its answer didn't come back. */
const unreachable = (err: unknown) => err instanceof APIError && !err.status

export function useNetworkChange(onKept?: (k: KeptInfo) => void) {
  const qc = useQueryClient()
  const [state, setState] = useState<ChangeState>({ kind: 'idle' })
  const alive = useRef(true)
  const onKeptRef = useRef(onKept)
  onKeptRef.current = onKept
  useEffect(() => {
    alive.current = true
    return () => {
      alive.current = false
    }
  }, [])

  const refresh = useCallback(() => {
    qc.invalidateQueries({ queryKey: networkKeys.interfaces })
    qc.invalidateQueries({ queryKey: networkKeys.pending })
  }, [qc])

  const kept = useCallback(
    (iface: string, address?: string) => {
      setState({ kind: 'idle' })
      refresh()
      onKeptRef.current?.({ iface, address })
    },
    [refresh],
  )

  const apply = useCallback(
    async (iface: string, change: Omit<InterfaceChange, 'confirm_token'>) => {
      const token = newConfirmToken()
      setState({ kind: 'applying', iface })
      const wanted = change.dhcp ? undefined : change.ipv4_address
      try {
        const answer = await changeInterface(iface, { ...change, confirm_token: token })
        if (!alive.current) return
        if (answer.status !== 'pending') {
          kept(iface, wanted)
          return
        }
        const revertAt = answer.revert_at
          ? Date.parse(answer.revert_at)
          : Date.now() + KEEP_WINDOW_MS
        const address = answer.ipv4_address?.[0] ?? wanted
        setState({ kind: 'keeping', iface, revertAt })
        try {
          await keepChange()
          if (alive.current) kept(iface, address)
        } catch (err) {
          if (!alive.current) return
          if (unreachable(err)) {
            setState({ kind: 'moved', iface, revertAt, address, token, dhcp: change.dhcp })
          } else {
            setState({
              kind: 'failed',
              iface,
              message: err instanceof Error ? err.message : String(err),
            })
            refresh()
          }
        }
      } catch (err) {
        if (!alive.current) return
        if (unreachable(err)) {
          // The answer never came: the address the page used went with the change.
          setState({
            kind: 'moved',
            iface,
            revertAt: Date.now() + KEEP_WINDOW_MS,
            address: wanted,
            token,
            dhcp: change.dhcp,
          })
        } else {
          setState({
            kind: 'failed',
            iface,
            message: err instanceof Error ? err.message : String(err),
          })
        }
      }
    },
    [kept, refresh],
  )

  // While moved: try to keep it from here. An answer means nOS is reachable
  // here again: kept (the address didn't really go), kept at the new address
  // meanwhile, or the time ran out and the previous settings are back.
  useEffect(() => {
    if (state.kind !== 'moved') return
    let stop = false
    let timer: ReturnType<typeof setTimeout> | undefined
    const { iface, address } = state
    const tryHere = async () => {
      try {
        await keepChange()
        if (!stop) kept(iface, address)
        return
      } catch (err) {
        if (stop) return
        if (!unreachable(err)) {
          // nOS answers here, and nothing waits any more.
          const now = await listInterfaces().catch(() => [])
          if (stop) return
          const it = now.find((i) => i.name === iface)
          const at = it?.ipv4_address ?? []
          if (address && at.some((a) => bareAddress(a) === bareAddress(address))) {
            kept(iface, address)
          } else {
            setState({ kind: 'back', iface, address: at[0] })
            refresh()
          }
          return
        }
      }
      timer = setTimeout(tryHere, RETRY_MS)
    }
    timer = setTimeout(tryHere, RETRY_MS)
    return () => {
      stop = true
      if (timer) clearTimeout(timer)
    }
  }, [state, kept, refresh])

  const dismiss = useCallback(() => setState({ kind: 'idle' }), [])

  return { state, apply, dismiss }
}

/** Seconds left until revertAt, updated each second. */
export function useSecondsLeft(revertAt: number | undefined): number {
  const [now, setNow] = useState(() => Date.now())
  useEffect(() => {
    if (revertAt === undefined) return
    const t = setInterval(() => setNow(Date.now()), 1000)
    return () => clearInterval(t)
  }, [revertAt])
  return revertAt === undefined ? 0 : Math.max(0, (revertAt - now) / 1000)
}
