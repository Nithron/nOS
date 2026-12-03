/**
 * HTTPS certificates (pre-v1 F-12, drawn by the site session): the DNS
 * challenge through lego with a provider's API, or the HTTP challenge. The
 * provider's secrets are write-only: a saved one is sent back as ***.
 */
import type { ConfigureHTTPSRequest, HTTPSConfig } from '@/api/net.types'

export type Method = 'dns_01' | 'http_01'
export type Provider = 'cloudflare' | 'route53' | 'rfc2136'

export interface Field {
  key: string
  label: string
  secret?: boolean
  optional?: boolean
  help?: string
  choices?: readonly { value: string; label: string }[]
  initial?: string
}

export const PROVIDERS: readonly { value: Provider; label: string }[] = [
  { value: 'cloudflare', label: 'Cloudflare' },
  { value: 'route53', label: 'Amazon Route 53' },
  { value: 'rfc2136', label: 'Your own DNS server (RFC 2136)' },
]

/** lego's names (miekg/dns): an FQDN with its final dot. */
export const TSIG_ALGORITHMS = [
  { value: 'hmac-sha256.', label: 'hmac-sha256' },
  { value: 'hmac-sha512.', label: 'hmac-sha512' },
  { value: 'hmac-sha384.', label: 'hmac-sha384' },
  { value: 'hmac-sha224.', label: 'hmac-sha224' },
  { value: 'hmac-sha1.', label: 'hmac-sha1 (old)' },
] as const

export const FIELDS: Record<Provider, readonly Field[]> = {
  cloudflare: [{ key: 'CLOUDFLARE_DNS_API_TOKEN', label: 'API token', secret: true }],
  route53: [
    { key: 'AWS_ACCESS_KEY_ID', label: 'Access key ID' },
    { key: 'AWS_SECRET_ACCESS_KEY', label: 'Secret access key', secret: true },
    { key: 'AWS_REGION', label: 'Region', initial: 'us-east-1' },
    {
      key: 'AWS_HOSTED_ZONE_ID',
      label: 'Hosted zone ID (optional)',
      optional: true,
      help: 'Leave empty and nOS finds the zone by the domain.',
    },
  ],
  rfc2136: [
    {
      key: 'RFC2136_NAMESERVER',
      label: 'Server',
      help: 'Address and port, for example 192.168.1.2:53',
    },
    { key: 'RFC2136_TSIG_KEY', label: 'TSIG key name' },
    { key: 'RFC2136_TSIG_SECRET', label: 'TSIG secret', secret: true },
    {
      key: 'RFC2136_TSIG_ALGORITHM',
      label: 'Algorithm',
      choices: TSIG_ALGORITHMS,
      initial: 'hmac-sha256.',
    },
  ],
}

/** The Cloudflare token's permissions, as lego's Cloudflare page names them. */
export const CLOUDFLARE_PERMISSIONS = ['Zone / Zone / Read', 'Zone / DNS / Edit'] as const
export const CLOUDFLARE_TOKEN_DOCS =
  'https://developers.cloudflare.com/fundamentals/api/get-started/create-token/'

export type Secret =
  | { state: 'new'; value: string }
  | { state: 'set' }
  | { state: 'replace'; value: string }

export interface CertForm {
  method: Method
  domain: string
  email: string
  provider: Provider
  values: Record<string, string>
  secrets: Record<string, Secret>
  staging: boolean
}

function providerDefaults(p: Provider): Pick<CertForm, 'values' | 'secrets'> {
  const values: Record<string, string> = {}
  const secrets: Record<string, Secret> = {}
  for (const f of FIELDS[p]) {
    if (f.secret) secrets[f.key] = { state: 'new', value: '' }
    else values[f.key] = f.initial ?? ''
  }
  return { values, secrets }
}

export function newCertForm(): CertForm {
  return {
    method: 'dns_01',
    domain: '',
    email: '',
    provider: 'cloudflare',
    staging: false,
    ...providerDefaults('cloudflare'),
  }
}

/** Another provider starts with its own fields empty. */
export function withProvider(f: CertForm, p: Provider): CertForm {
  return { ...f, provider: p, ...providerDefaults(p) }
}

/** The saved settings as the Change dialog shows them: the provider's
 * values nOS keeps, its secrets as set. */
export function formFromConfig(c: HTTPSConfig): CertForm {
  const f = newCertForm()
  const provider = (PROVIDERS.find((p) => p.value === c.dns_provider)?.value ??
    'cloudflare') as Provider
  const withP = withProvider(f, provider)
  for (const k of Object.keys(withP.secrets)) withP.secrets[k] = { state: 'set' }
  for (const [k, v] of Object.entries(c.dns_settings ?? {})) {
    if (k in withP.values) withP.values[k] = k === 'RFC2136_TSIG_KEY' ? v.replace(/\.$/, '') : v
  }
  return {
    ...withP,
    method: c.mode === 'http_01' ? 'http_01' : 'dns_01',
    domain: c.domain ?? '',
    email: c.email ?? '',
    staging: c.directory === 'staging',
  }
}

const DOMAIN =
  /^(?=.{1,253}$)[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?(?:\.[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?)+$/i
const EMAIL = /^[^\s@]+@[^\s@]+\.[^\s@]+$/

export const WILDCARD = 'One name, such as nas.example.com. Wildcard names are not offered.'

/** What the form still needs, by field (a provider field by its key). */
export function certProblems(f: CertForm, editing = false): Record<string, string> {
  const p: Record<string, string> = {}
  const d = f.domain.trim()
  if (d.includes('*')) p.domain = WILDCARD
  else if (!DOMAIN.test(d)) p.domain = 'A domain name is needed, such as nas.example.com.'
  if (!EMAIL.test(f.email.trim())) p.email = 'An email address is needed.'
  if (f.method === 'dns_01') {
    for (const field of FIELDS[f.provider]) {
      if (field.optional) continue
      if (field.secret) {
        const s = f.secrets[field.key]
        if (s?.state === 'set' && editing) continue // kept
        if (!s || s.state === 'set' || s.value.trim() === '')
          p[field.key] = `${field.label} is needed.`
      } else if (!(f.values[field.key] ?? '').trim()) p[field.key] = `${field.label} is needed.`
    }
  }
  return p
}

/** The request nosd gets. A saved secret goes back as ***, kept. */
export function certRequest(f: CertForm): ConfigureHTTPSRequest {
  const base = { mode: f.method, domain: f.domain.trim().toLowerCase(), email: f.email.trim() }
  if (f.method === 'http_01') return base
  const creds: Record<string, string> = {}
  for (const field of FIELDS[f.provider]) {
    if (field.secret) {
      const s = f.secrets[field.key]
      creds[field.key] = s?.state === 'set' ? '***' : (s?.value ?? '')
    } else {
      let v = (f.values[field.key] ?? '').trim()
      if (field.key === 'RFC2136_TSIG_KEY' && v && !v.endsWith('.')) v += '.' // lego wants the FQDN
      if (v) creds[field.key] = v
    }
  }
  return {
    ...base,
    dns_provider: f.provider,
    dns_credentials: creds,
    directory: f.staging ? 'staging' : 'production',
  }
}

/** lego's least-privilege Route 53 policy (lego 4.9.1's own text), with the
 * record name and, when known, the hosted zone filled in. */
export function route53Policy(domain: string, zoneId: string): string {
  const zone = zoneId.trim() || 'Z11111112222222333333'
  const name = `_acme-challenge.${domain.trim().toLowerCase() || 'example.com'}`
  return JSON.stringify(
    {
      Version: '2012-10-17',
      Statement: [
        { Effect: 'Allow', Action: 'route53:GetChange', Resource: 'arn:aws:route53:::change/*' },
        { Effect: 'Allow', Action: 'route53:ListHostedZonesByName', Resource: '*' },
        {
          Effect: 'Allow',
          Action: ['route53:ListResourceRecordSets'],
          Resource: [`arn:aws:route53:::hostedzone/${zone}`],
        },
        {
          Effect: 'Allow',
          Action: ['route53:ChangeResourceRecordSets'],
          Resource: [`arn:aws:route53:::hostedzone/${zone}`],
          Condition: {
            'ForAllValues:StringEquals': {
              'route53:ChangeResourceRecordSetsNormalizedRecordNames': [name],
              'route53:ChangeResourceRecordSetsRecordTypes': ['TXT'],
            },
          },
        },
      ],
    },
    null,
    2,
  )
}

export type CardState =
  | { kind: 'none' }
  | { kind: 'pending' }
  | { kind: 'active'; until?: string; staging: boolean; renewsFrom?: string }
  | { kind: 'renewal-failed'; until?: string; error: string }
  | { kind: 'failed'; error: string }

const RENEW_DAYS = 30

/** What the HTTPS card says about the certificate. */
export function cardState(c: HTTPSConfig | undefined): CardState {
  if (!c || c.mode === 'self_signed') return { kind: 'none' }
  if (c.status === 'pending' || c.status === 'renewing') return { kind: 'pending' }
  if (c.status === 'failed') return { kind: 'failed', error: c.error_message ?? '' }
  if (c.renewal_error) return { kind: 'renewal-failed', until: c.expiry, error: c.renewal_error }
  const renewsFrom = c.expiry
    ? new Date(new Date(c.expiry).getTime() - RENEW_DAYS * 86400_000).toISOString()
    : undefined
  return { kind: 'active', until: c.expiry, staging: c.directory === 'staging', renewsFrom }
}

export function methodLabel(c: HTTPSConfig): string {
  if (c.mode === 'http_01') return 'HTTP challenge'
  if (c.mode === 'dns_01') {
    const p = PROVIDERS.find((x) => x.value === c.dns_provider)?.label
    return p ? `DNS challenge, ${p}` : 'DNS challenge'
  }
  return 'Self-signed'
}
