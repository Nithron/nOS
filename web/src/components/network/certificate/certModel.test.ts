import { describe, expect, it } from 'vitest'
import {
  cardState,
  certProblems,
  certRequest,
  formFromConfig,
  newCertForm,
  route53Policy,
  withProvider,
  WILDCARD,
} from './certModel'

describe('the certificate form', () => {
  it('refuses a wildcard with its sentence, and needs the provider fields', () => {
    const f = { ...newCertForm(), domain: '*.example.com', email: 'alex@example.com' }
    const p = certProblems(f)
    expect(p.domain).toBe(WILDCARD)
    expect(p.CLOUDFLARE_DNS_API_TOKEN).toBe('API token is needed.')
    expect(certProblems({ ...f, method: 'http_01', domain: 'nas.example.com' })).toEqual({})
  })

  it('sends a saved secret as ***, and the TSIG key as an FQDN', () => {
    const saved = formFromConfig({
      mode: 'dns_01',
      domain: 'nas.example.com',
      email: 'a@example.com',
      dns_provider: 'rfc2136',
      status: 'active',
      directory: 'staging',
    })
    saved.values.RFC2136_NAMESERVER = '192.168.1.2:53'
    saved.values.RFC2136_TSIG_KEY = 'nos-acme'
    expect(certProblems(saved, true)).toEqual({})
    expect(certRequest(saved)).toEqual({
      mode: 'dns_01',
      domain: 'nas.example.com',
      email: 'a@example.com',
      dns_provider: 'rfc2136',
      directory: 'staging',
      dns_credentials: {
        RFC2136_NAMESERVER: '192.168.1.2:53',
        RFC2136_TSIG_KEY: 'nos-acme.',
        RFC2136_TSIG_SECRET: '***',
        RFC2136_TSIG_ALGORITHM: 'hmac-sha256.',
      },
    })
  })

  it("starts Route 53 in us-east-1 and fills lego's policy", () => {
    const f = withProvider(newCertForm(), 'route53')
    expect(f.values.AWS_REGION).toBe('us-east-1')
    const policy = route53Policy('NAS.example.com', 'Z0123')
    expect(policy).toContain('"arn:aws:route53:::hostedzone/Z0123"')
    expect(policy).toContain('"_acme-challenge.nas.example.com"')
    expect(route53Policy('nas.example.com', '')).toContain('Z11111112222222333333')
  })
})

describe('the HTTPS card', () => {
  it('says pending, active, staging, failed and a failed renewal', () => {
    const base = {
      mode: 'dns_01' as const,
      domain: 'nas.example.com',
      status: 'active' as const,
      expiry: '2027-03-03T22:00:00Z',
    }
    expect(cardState({ ...base, status: 'pending' }).kind).toBe('pending')
    expect(cardState(base)).toEqual({
      kind: 'active',
      until: base.expiry,
      staging: false,
      renewsFrom: '2027-02-01T22:00:00.000Z',
    })
    expect(cardState({ ...base, directory: 'staging' })).toMatchObject({
      kind: 'active',
      staging: true,
    })
    expect(cardState({ ...base, status: 'failed', error_message: 'lego: no zone' })).toEqual({
      kind: 'failed',
      error: 'lego: no zone',
    })
    expect(cardState({ ...base, renewal_error: 'cloudflare: 403' })).toEqual({
      kind: 'renewal-failed',
      until: base.expiry,
      error: 'cloudflare: 403',
    })
    expect(cardState({ mode: 'self_signed', status: 'active' }).kind).toBe('none')
  })
})
