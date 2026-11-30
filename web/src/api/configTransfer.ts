import http from '@/lib/nos-client'

/** One thing in a settings file, and what the import did with it (D-12). */
export interface ImportItem {
  section: string
  name: string
  result: 'created' | 'updated' | 'unchanged' | 'failed'
  detail?: string
  /** a new user's password, shown this once */
  password?: string
}

export interface ImportResult {
  dry_run: boolean
  items: ImportItem[]
  failed: number
}

export const configTransferApi = {
  export: () => http.getBlob('/v1/system/export'),
  import: (file: unknown, dryRun: boolean) =>
    http.post<ImportResult>(`/v1/system/import${dryRun ? '?dry_run=1' : ''}`, file),
}

export const SECTION_LABELS: Record<string, string> = {
  users: 'User',
  groups: 'Group',
  shares: 'Share',
  schedules: 'Schedules',
  system: 'System',
  policy: 'Policy',
  appearance: 'Appearance',
  apps: 'App',
}
