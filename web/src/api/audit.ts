import { useInfiniteQuery, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import http from '@/lib/nos-client'

/** One entry of the audit log (nosd internal/audit, decision D-10). */
export interface AuditEntry {
  seq: number
  time: string
  actor: { uid?: string; username?: string; via: string; ip?: string }
  action: string
  target?: Record<string, string>
  status: number
  outcome: 'ok' | 'failed'
  detail?: string
}

export interface AuditVerify {
  ok: boolean
  entries: number
  broken: { seq: number; file: string; reason: string } | null
}

const PAGE = 100

export const auditApi = {
  list: (q: string, before?: number) =>
    http.get<{ entries: AuditEntry[] }>('/v1/audit', { q: q || undefined, before, limit: PAGE }),
  verify: () => http.get<AuditVerify>('/v1/audit/verify'),
  settings: () => http.get<{ retention_days: number }>('/v1/audit/settings'),
  setRetention: (days: number) =>
    http.put<{ retention_days: number }>('/v1/audit/settings', { retention_days: days }),
  export: (format: 'csv' | 'jsonl', q: string) =>
    http.getBlob('/v1/audit/export', {
      format: format === 'csv' ? 'csv' : undefined,
      q: q || undefined,
    }),
}

/** The log, newest first, a page at a time. */
export function useAuditLog(q: string) {
  return useInfiniteQuery({
    queryKey: ['audit', q],
    queryFn: ({ pageParam }) => auditApi.list(q, pageParam),
    initialPageParam: undefined as number | undefined,
    getNextPageParam: (last) =>
      last.entries.length === PAGE ? last.entries[last.entries.length - 1].seq : undefined,
  })
}

export function useAuditVerify() {
  return useQuery({ queryKey: ['audit', 'verify'], queryFn: auditApi.verify })
}

export function useAuditSettings() {
  const qc = useQueryClient()
  const query = useQuery({ queryKey: ['audit', 'settings'], queryFn: auditApi.settings })
  const save = useMutation({
    mutationFn: auditApi.setRetention,
    onSuccess: () => qc.invalidateQueries({ queryKey: ['audit'] }),
  })
  return { ...query, save }
}

/** How the entry was made, in words. */
export function viaWords(via: string): string {
  if (via === 'session') return 'Signed in'
  if (via.startsWith('token:')) return 'API token'
  if (via === 'anonymous') return 'Sign-in page'
  if (via === 'setup') return 'Setup'
  if (via === 'recovery') return 'Recovery'
  return via
}
