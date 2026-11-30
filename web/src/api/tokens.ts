import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import http from '@/lib/nos-client'

/** An API token for a service (nAI, a script, nosctl). Its value is shown once. */
export interface ApiToken {
  id: string
  name: string
  type: string
  scopes: string[]
  owner_uid: string
  created_at: string
  expires_at?: string
  last_used_at?: string
  last_used_ip?: string
}

export interface TokenList {
  tokens: ApiToken[]
  /** The areas a scope names: <area>:read, <area>:write. */
  areas: string[]
}

export interface NewToken {
  name: string
  scopes: string[]
  /** "" (never), "30d", "1y"… */
  expires: string
}

/** What each area covers, for the scope picker. */
export const AREA_LABELS: Record<string, string> = {
  shares: 'Shares',
  pools: 'Pools and disks',
  snapshots: 'Pool snapshots',
  backups: 'Backups',
  apps: 'Apps',
  system: 'Health and monitoring',
}

export const EXPIRY_CHOICES = [
  { value: '30d', label: '30 days' },
  { value: '90d', label: '90 days' },
  { value: '1y', label: '1 year' },
  { value: 'never', label: 'Never' },
] as const

/** Scopes from the picker: write implies read. */
export function scopesFrom(picked: Record<string, 'none' | 'read' | 'write'>): string[] {
  const out: string[] = []
  for (const [area, level] of Object.entries(picked)) {
    if (level === 'read' || level === 'write') out.push(`${area}:read`)
    if (level === 'write') out.push(`${area}:write`)
  }
  return out
}

export const tokensApi = {
  list: () => http.get<TokenList>('/v1/tokens'),
  create: (t: NewToken) => http.post<{ token: ApiToken; value: string }>('/v1/tokens', t),
  revoke: (id: string) => http.del<void>(`/v1/tokens/${encodeURIComponent(id)}`),
}

const tokensKey = ['api-tokens'] as const

export function useApiTokens() {
  return useQuery({ queryKey: tokensKey, queryFn: tokensApi.list })
}

export function useApiTokenMutations() {
  const qc = useQueryClient()
  const refresh = () => qc.invalidateQueries({ queryKey: tokensKey })
  return {
    create: useMutation({ mutationFn: tokensApi.create, onSuccess: refresh }),
    revoke: useMutation({ mutationFn: tokensApi.revoke, onSuccess: refresh }),
  }
}
