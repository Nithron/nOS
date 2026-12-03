import { createContext, useContext, useEffect, useMemo, useState } from 'react'
import http, { APIError, ProxyMisconfiguredError } from '@/lib/nos-client'

export type GlobalNotice = {
  kind: 'error' | 'info' | 'success'
  title: string
  message?: string
  action?: { label: string; to: string }
}

type Ctx = {
  notice: GlobalNotice | null
  setNotice: (n: GlobalNotice | null) => void
}

const Ctx = createContext<Ctx | null>(null)

/** How often nOS is asked whether it answers. */
const CHECK_EVERY_MS = 10_000

const UNREACHABLE = 'nOS is not answering'
const PROXY = 'Backend unreachable or proxy misconfigured'

/**
 * Whether an error means nOS can't be reached: no answer at all (the
 * network, a timeout: no status) or the proxy's own "bad gateway" family.
 * A 401 or 403 is an answer.
 */
export function unreachable(e: unknown): boolean {
  if (e instanceof ProxyMisconfiguredError) return false
  const status = e instanceof APIError ? e.status : undefined
  return status === undefined || status === 502 || status === 503 || status === 504
}

export function GlobalNoticeProvider({ children }: { children: React.ReactNode }) {
  const [notice, setNotice] = useState<GlobalNotice | null>(null)

  // Ask nOS every 10 s, and at once when the window gets focus. One timer at
  // a time and one question at a time (pre-v1 #98: each focus started another
  // 10 s loop beside the running ones, and a nosd that was down raised no
  // banner, only an HTML answer from a misconfigured proxy did).
  useEffect(() => {
    let stopped = false
    let timer: ReturnType<typeof setTimeout> | undefined
    let asking = false

    const ours = (n: GlobalNotice | null) => !!n && (n.title === UNREACHABLE || n.title === PROXY)

    async function check() {
      if (stopped || asking) return
      clearTimeout(timer)
      asking = true
      try {
        await http.setup.getState()
        if (!stopped) setNotice((n) => (ours(n) ? null : n))
      } catch (e) {
        if (stopped) return
        if (e instanceof ProxyMisconfiguredError) {
          setNotice({
            kind: 'error',
            title: PROXY,
            message: 'The server didn’t return JSON. This usually means the reverse proxy is serving HTML at /api/* (try Caddy config).',
            action: { label: 'Troubleshooting', to: '/help/proxy' },
          })
        } else if (unreachable(e)) {
          setNotice({
            kind: 'error',
            title: UNREACHABLE,
            message: 'The web interface can’t reach nOS. It keeps asking, and this goes away when nOS answers again.',
          })
        }
      } finally {
        asking = false
        if (!stopped) timer = setTimeout(check, CHECK_EVERY_MS)
      }
    }

    check()
    const onFocus = () => { check() }
    window.addEventListener('focus', onFocus)
    return () => {
      stopped = true
      clearTimeout(timer)
      window.removeEventListener('focus', onFocus)
    }
  }, [])

  const value = useMemo(() => ({ notice, setNotice }), [notice])
  return <Ctx.Provider value={value}>{children}</Ctx.Provider>
}

export function useGlobalNotice() {
  const ctx = useContext(Ctx)
  if (!ctx) throw new Error('useGlobalNotice must be used within GlobalNoticeProvider')
  return ctx
}


