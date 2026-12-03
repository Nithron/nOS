import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { render, screen, act } from '@testing-library/react'
import http, { APIError } from '@/lib/nos-client'
import { GlobalNoticeProvider, useGlobalNotice, unreachable } from '../globalNotice'

vi.mock('@/lib/nos-client', async (orig) => {
  const real = await orig<typeof import('@/lib/nos-client')>()
  return { ...real, default: { setup: { getState: vi.fn() } } }
})

function Show() {
  const { notice } = useGlobalNotice()
  return <p>{notice ? notice.title : 'no notice'}</p>
}

const flush = () => act(async () => { await Promise.resolve(); await Promise.resolve() })

describe('GlobalNoticeProvider', () => {
  beforeEach(() => { vi.useFakeTimers(); vi.mocked(http.setup.getState).mockReset() })
  afterEach(() => { vi.useRealTimers() })

  // pre-v1 #98: each focus started another 10 s loop beside the running ones.
  it('keeps one 10 s check however often the window gets focus', async () => {
    vi.mocked(http.setup.getState).mockResolvedValue({} as never)
    render(<GlobalNoticeProvider><Show /></GlobalNoticeProvider>)
    await flush()
    for (let i = 0; i < 5; i++) {
      act(() => { window.dispatchEvent(new Event('focus')) })
      await flush()
    }
    const afterFocus = vi.mocked(http.setup.getState).mock.calls.length // 1 + 5
    await act(async () => { vi.advanceTimersByTime(10_000) })
    await flush()
    await act(async () => { vi.advanceTimersByTime(10_000) })
    await flush()
    expect(vi.mocked(http.setup.getState).mock.calls.length - afterFocus).toBe(2)
  })

  // pre-v1 #98: a nosd that was down raised no banner.
  it('says so when nOS does not answer, and clears it when it does', async () => {
    vi.mocked(http.setup.getState).mockRejectedValue(new APIError('Network Error'))
    render(<GlobalNoticeProvider><Show /></GlobalNoticeProvider>)
    await flush()
    expect(screen.getByText('nOS is not answering')).toBeInTheDocument()
    vi.mocked(http.setup.getState).mockResolvedValue({} as never)
    await act(async () => { vi.advanceTimersByTime(10_000) })
    await flush()
    expect(screen.getByText('no notice')).toBeInTheDocument()
  })

  it('tells an answer from no answer', () => {
    expect(unreachable(new APIError('Network Error'))).toBe(true)
    expect(unreachable(new APIError('Bad Gateway', 502))).toBe(true)
    expect(unreachable(new APIError('Unauthorized', 401))).toBe(false)
    expect(unreachable(new APIError('Forbidden', 403))).toBe(false)
  })
})
