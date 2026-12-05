import { describe, it, expect } from 'vitest'
import { render } from '@testing-library/react'
import { EmptyState } from '../empty-state'
import { icons as pixel } from '@/vendor/nithron-icons/index.js'

describe('EmptyState', () => {
  it('draws the empty drawing at 32 px above the sentence on a whole screen', () => {
    const { container } = render(<EmptyState picture title="No shares configured" />)

    const drawings = container.querySelectorAll('svg')
    expect(drawings).toHaveLength(1)
    const drawing = drawings[0]
    expect(drawing.getAttribute('width')).toBe('32')
    expect(drawing.getAttribute('aria-hidden')).toBe('true')
    expect(drawing.querySelector('path')?.getAttribute('d')).toBe(pixel.empty.path)
    expect(drawing.nextElementSibling?.textContent).toBe('No shares configured')
  })

  it('keeps the sentence alone in a small panel', () => {
    const { container } = render(<EmptyState title="No devices found" />)

    expect(container.querySelector('svg')).toBeNull()
  })
})
