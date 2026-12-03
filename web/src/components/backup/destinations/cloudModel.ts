/**
 * A cloud destination (pre-v1 F-10, part c): the services, the fields each
 * takes, the request nosd gets, and the words for what went wrong. nOS
 * keeps the settings in nos-agent; the secrets are never shown again.
 */
import type { CreateDestinationRequest, Destination } from '@/api/backup.types'

export type Service = 's3' | 'b2' | 'sftp' | 'webdav'

export interface Choice {
  value: string
  label: string
}

export const SERVICES: readonly { value: Service; label: string }[] = [
  { value: 's3', label: 'S3 or compatible' },
  { value: 'b2', label: 'Backblaze B2' },
  { value: 'sftp', label: 'SFTP' },
  { value: 'webdav', label: 'WebDAV' },
]

export const S3_PROVIDERS: readonly Choice[] = [
  { value: 'AWS', label: 'Amazon S3' },
  { value: 'Cloudflare', label: 'Cloudflare R2' },
  { value: 'Minio', label: 'MinIO' },
  { value: 'Wasabi', label: 'Wasabi' },
  { value: 'Other', label: 'Other' },
]

export const WEBDAV_VENDORS: readonly Choice[] = [
  { value: 'nextcloud', label: 'Nextcloud' },
  { value: 'owncloud', label: 'ownCloud' },
  { value: 'other', label: 'Other' },
]

export const SECRET_HELP = 'nOS keeps this readable by root only and never shows it again.'

export interface Field {
  /** An rclone parameter, or "bucket" and "folder" (they make the path). */
  key: string
  label: string
  secret?: boolean
  optional?: boolean
  help?: string
  /** Shown in mono under the field, after help. */
  example?: string
  choices?: readonly Choice[]
  numeric?: boolean
  /** Shown only when this holds for the values typed. */
  when?: (v: Values) => boolean
}

export type Values = Record<string, string>

const folder = (help?: string): Field => ({
  key: 'folder',
  label: 'Folder',
  optional: !!help,
  help,
})

export const FIELDS: Record<Service, readonly Field[]> = {
  s3: [
    { key: 'provider', label: 'Provider', choices: S3_PROVIDERS },
    {
      key: 'endpoint',
      label: 'Endpoint',
      help: 'The address of the service, for example',
      example: 'https://s3.eu-central-1.wasabisys.com',
      when: (v) => v.provider !== 'AWS',
    },
    // Amazon needs a region; the others may have none.
    {
      key: 'region',
      label: 'Region',
      help: 'For example eu-central-1.',
      when: (v) => v.provider === 'AWS',
    },
    {
      key: 'region',
      label: 'Region',
      optional: true,
      help: 'Leave empty if the provider has none.',
      when: (v) => v.provider !== 'AWS',
    },
    { key: 'access_key_id', label: 'Access key ID' },
    { key: 'secret_access_key', label: 'Secret access key', secret: true },
    { key: 'bucket', label: 'Bucket' },
    folder('Leave empty for the top of the bucket.'),
  ],
  b2: [
    { key: 'account', label: 'Account ID' },
    { key: 'key', label: 'Application key', secret: true },
    { key: 'bucket', label: 'Bucket' },
    folder('Leave empty for the top of the bucket.'),
  ],
  sftp: [
    { key: 'host', label: 'Host' },
    { key: 'port', label: 'Port', numeric: true },
    { key: 'user', label: 'User' },
    { key: 'pass', label: 'Password', secret: true },
    folder(),
  ],
  webdav: [
    { key: 'url', label: 'URL' },
    { key: 'vendor', label: 'Vendor', choices: WEBDAV_VENDORS },
    { key: 'user', label: 'User' },
    { key: 'pass', label: 'Password', secret: true },
    folder(),
  ],
}

/** What a new form holds for a service. */
export const initialValues = (s: Service): Values =>
  s === 's3'
    ? { provider: 'AWS' }
    : s === 'sftp'
      ? { port: '22' }
      : s === 'webdav'
        ? { vendor: 'nextcloud' }
        : {}

export const shownFields = (s: Service, v: Values): Field[] =>
  FIELDS[s].filter((f) => !f.when || f.when(v))

// nosd's and nos-agent's rule for the path (pkg/backup/replication.go).
const PATH = /^[A-Za-z0-9._/-]{1,200}$/
const BUCKET = /^[A-Za-z0-9._-]{1,63}$/

/** The bucket and folder, or the folder, as nosd stores it. */
export function remotePath(s: Service, v: Values): string {
  const dir = (v.folder ?? '').trim().replace(/\/+$/, '')
  if (s === 's3' || s === 'b2') {
    const inside = dir.replace(/^\/+/, '')
    return inside ? `${(v.bucket ?? '').trim()}/${inside}` : (v.bucket ?? '').trim()
  }
  return dir
}

/** What is still missing or wrong, by field; empty when the form can go. */
export function problems(s: Service, v: Values): Record<string, string> {
  const out: Record<string, string> = {}
  for (const f of shownFields(s, v)) {
    const val = (v[f.key] ?? '').trim()
    if (!f.optional && val === '') out[f.key] = `${f.label} is needed.`
  }
  if (v.bucket && !BUCKET.test(v.bucket.trim())) out.bucket = 'Letters, digits, ".", "_" and "-".'
  const path = remotePath(s, v)
  if (path && (!PATH.test(path) || path.split('/').includes('..')))
    out.folder = 'Letters, digits, ".", "_", "-" and "/".'
  if (s === 'sftp' && v.port) {
    const n = Number(v.port)
    if (!Number.isInteger(n) || n < 1 || n > 65535) out.port = 'A port from 1 to 65535.'
  }
  if (s === 'webdav' && v.url && !/^https?:\/\/\S+$/.test(v.url.trim()))
    out.url = 'An address that starts with https:// or http://.'
  if (
    s === 's3' &&
    v.endpoint &&
    v.provider !== 'AWS' &&
    !/^https?:\/\/\S+$/.test(v.endpoint.trim())
  )
    out.endpoint = 'An address that starts with https:// or http://.'
  return out
}

/** The request nosd gets: the parameters go on to nos-agent, not stored. */
export function cloudRequest(name: string, s: Service, v: Values): CreateDestinationRequest {
  const params: Record<string, string> = {}
  for (const f of shownFields(s, v)) {
    if (f.key === 'bucket' || f.key === 'folder') continue
    const val = (v[f.key] ?? '').trim()
    if (val !== '') params[f.key] = val
  }
  return {
    name: name.trim(),
    type: 'rclone',
    enabled: true,
    backend: s,
    remote_path: remotePath(s, v),
    params,
  }
}

/** nos-recovery-<name>-<date>.txt, the name made safe for a file. */
export function recoveryFileName(name: string, given: Date): string {
  const slug =
    name
      .toLowerCase()
      .replace(/[^a-z0-9]+/g, '-')
      .replace(/^-+|-+$/g, '')
      .slice(0, 40) || 'destination'
  return `nos-recovery-${slug}-${given.toISOString().slice(0, 10)}.txt`
}

/** The second line of a failed check, when nosd could tell which it was. */
export function failureLine(code?: string): string | null {
  if (code === 'destination.credentials') return 'The credentials were refused.'
  if (code === 'destination.unreachable') return 'The endpoint did not answer.'
  return null
}

const providerLabel = (d: Destination): string | undefined =>
  [...S3_PROVIDERS, ...WEBDAV_VENDORS].find((c) => c.value === d.provider)?.label

/** "s3:family-backups/nos", and the provider's name to show after it. */
export function cloudWhere(d: Destination): { where: string; provider?: string } {
  const host = d.host ? `${d.host}:` : ''
  const provider = providerLabel(d)
  return {
    where: `${d.backend ?? 'rclone'}:${host}${d.remote_path ?? ''}`,
    provider: provider === 'Other' ? undefined : provider,
  }
}

/** A cloud destination whose recovery text nobody confirmed as saved. */
export const recoveryUnconfirmed = (d: Destination): boolean =>
  d.type === 'rclone' && !d.recovery_confirmed
