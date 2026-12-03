import { describe, it, expect, vi, beforeEach } from 'vitest'
import { render, screen } from '@testing-library/react'
import { MemoryRouter, Route, Routes } from 'react-router-dom'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import http from '@/lib/nos-client'
import { PoolDetails } from '../PoolDetails'

vi.mock('@/lib/nos-client', async (orig) => {
  const real = await orig<typeof import('@/lib/nos-client')>()
  return { ...real, default: { pools: { list: vi.fn(), getMountOptions: vi.fn() } } }
})
vi.mock('@/components/ui/toast', () => ({ toast: { success: vi.fn(), error: vi.fn() } }))

function renderAt(id: string) {
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
      <MemoryRouter initialEntries={[`/storage/${id}`]}>
        <Routes>
          <Route path="/storage/:id" element={<PoolDetails />} />
        </Routes>
      </MemoryRouter>
    </QueryClientProvider>,
  )
}

// pre-v1 #99: a failed list, or a pool that isn't there, showed "Loading the
// pool" for good; and the mount options showed a spinner when they couldn't
// be read.
describe('PoolDetails states', () => {
  beforeEach(() => { vi.clearAllMocks() })

  it('says the pools could not be loaded', async () => {
    vi.mocked(http.pools.list).mockRejectedValue(new Error('nosd is restarting'))
    renderAt('tank')
    expect(await screen.findByText('Could not load the pool.')).toBeInTheDocument()
    expect(screen.getByText('nosd is restarting')).toBeInTheDocument()
  })

  it('says there is no such pool', async () => {
    vi.mocked(http.pools.list).mockResolvedValue([{ id: 'other', mount: '/srv/other' }] as never)
    renderAt('tank')
    expect(await screen.findByText('No pool tank')).toBeInTheDocument()
  })

  it('says the mount options could not be read', async () => {
    vi.mocked(http.pools.list).mockResolvedValue([{ id: 'tank', mount: '/srv/tank', size: 10, used: 1, free: 9 }] as never)
    vi.mocked(http.pools.getMountOptions).mockRejectedValue(new Error('agent down'))
    renderAt('tank')
    expect(await screen.findByText("Could not read the mount options.")).toBeInTheDocument()
    expect(screen.getByText("agent down")).toBeInTheDocument()
    expect(screen.getByRole("button", { name: "Try again" })).toBeInTheDocument()
  })
})
