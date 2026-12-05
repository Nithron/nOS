import { describe, expect, it, vi } from 'vitest'
import { render, screen } from '@testing-library/react'
import { MemoryRouter } from 'react-router-dom'

// A share on SMB and NFS is two rows of the shares widget; they used to share
// a React key (the share's name), which React warns about and can mix up.
const dashboard = {
  shares: [
    { name: 'Family', path: '/srv/shares/Family', proto: 'SMB', state: 'active' },
    { name: 'Family', path: '/srv/shares/Family', proto: 'NFS', state: 'active' },
  ],
}

vi.mock('@/hooks/use-dashboard', () => ({
  useDashboard: () => ({ data: dashboard, isLoading: false, error: null, isFetching: false, refetch: vi.fn() }),
  useRefreshDashboard: () => vi.fn(),
  formatTimestamp: (s: string) => s,
}))
vi.mock('@/hooks/use-system-vitals', () => ({
  useSystemVitals: () => ({ data: undefined, isLoading: false, live: false }),
  formatUptime: () => '',
}))

import { Dashboard } from '../Dashboard'

describe('the dashboard shares widget', () => {
  it('shows a share on two protocols as two rows, without a duplicate key', () => {
    const error = vi.spyOn(console, 'error').mockImplementation(() => {})
    render(
      <MemoryRouter>
        <Dashboard />
      </MemoryRouter>,
    )
    expect(screen.getAllByText('Family')).toHaveLength(2)
    const keyWarnings = error.mock.calls.filter((c) => String(c[0]).includes('same key'))
    error.mockRestore()
    expect(keyWarnings).toEqual([])
  })
})
