import { describe, it, expect, vi, beforeEach } from 'vitest'
import { render, screen, fireEvent, waitFor } from '@testing-library/react'
import { MemoryRouter, Route, Routes } from 'react-router-dom'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { toast } from '@/components/ui/toast'
import { appsApi } from '@/api/apps'
import { AppDetails } from '../AppDetails'

vi.mock('@/api/apps', () => ({
  appsApi: {
    getApp: vi.fn(),
    getAppEvents: vi.fn(),
    startApp: vi.fn(),
    stopApp: vi.fn(),
    restartApp: vi.fn(),
    forceHealthCheck: vi.fn(),
    streamLogs: vi.fn(() => ({ close: vi.fn(), onmessage: null, onerror: null, addEventListener: vi.fn() })),
  },
}))

vi.mock('@/components/ui/toast', () => ({
  toast: { success: vi.fn(), error: vi.fn() },
}))

const app = (status: string) => ({
  id: 'jellyfin', name: 'Jellyfin', version: '10.10', status, params: {}, ports: [], urls: [],
  health: { status: 'unknown', containers: [], checked_at: '2026-12-03T17:00:00Z' },
  installed_at: '2026-12-01T10:00:00Z', updated_at: '2026-12-01T10:00:00Z', snapshots: [],
})

function renderPage() {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } })
  render(
    <QueryClientProvider client={qc}>
      <MemoryRouter initialEntries={['/apps/jellyfin']}>
        <Routes>
          <Route path="/apps/:id" element={<AppDetails />} />
        </Routes>
      </MemoryRouter>
    </QueryClientProvider>,
  )
}

// An app action nOS refuses says so (pre-v1 #96: start, stop, restart,
// delete, rollback and the health check failed without a word).
describe('AppDetails action errors', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    vi.mocked(appsApi.getAppEvents).mockResolvedValue({ events: [] } as never)
  })

  it('says why a start failed', async () => {
    vi.mocked(appsApi.getApp).mockResolvedValue(app('stopped') as never)
    vi.mocked(appsApi.startApp).mockRejectedValue(new Error('Docker is not running'))
    renderPage()
    fireEvent.click(await screen.findByRole('button', { name: /start/i }))
    await waitFor(() => expect(toast.error).toHaveBeenCalled())
    expect(vi.mocked(toast.error).mock.calls[0][0]).toMatch(/could not start.*docker is not running/i)
  })

  it('says why a stop failed', async () => {
    vi.mocked(appsApi.getApp).mockResolvedValue(app('running') as never)
    vi.mocked(appsApi.stopApp).mockRejectedValue(new Error('timed out'))
    renderPage()
    fireEvent.click(await screen.findByRole('button', { name: /^stop$/i }))
    await waitFor(() => expect(toast.error).toHaveBeenCalled())
    expect(vi.mocked(toast.error).mock.calls[0][0]).toMatch(/could not stop.*timed out/i)
  })
})
