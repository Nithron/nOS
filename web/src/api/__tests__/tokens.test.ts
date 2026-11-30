import { describe, it, expect } from 'vitest'
import { scopesFrom } from '../tokens'

describe('API token scopes', () => {
  it('turns the picker into scopes; change implies read', () => {
    expect(scopesFrom({ shares: 'read', apps: 'write', pools: 'none' })).toEqual([
      'shares:read',
      'apps:read',
      'apps:write',
    ])
    expect(scopesFrom({ shares: 'none' })).toEqual([])
  })
})
