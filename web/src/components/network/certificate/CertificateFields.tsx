/**
 * The certificate's settings (pre-v1 F-12, drawn by the site session): the
 * method, the name, the email, and for the DNS challenge the provider and
 * its fields. Used by the remote access wizard and the HTTPS card's Change.
 */
import { useState } from 'react'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import {
  CLOUDFLARE_PERMISSIONS,
  CLOUDFLARE_TOKEN_DOCS,
  FIELDS,
  PROVIDERS,
  route53Policy,
  withProvider,
  type CertForm,
  type Field,
  type Method,
  type Provider,
  type Secret,
} from './certModel'

const SECRET_HELP = 'nOS keeps this readable by root only and never shows it again.'

const METHODS: readonly { value: Method; name: string; line: string }[] = [
  {
    value: 'dns_01',
    name: 'DNS challenge',
    line: "Nothing has to be open to the internet. The name may point at this NAS's address on your network. nOS adds one record to your domain through your DNS provider's API.",
  },
  {
    value: 'http_01',
    name: 'HTTP challenge',
    line: 'Ports 80 and 443 must be open to the internet, and the name must point at this NAS from the internet.',
  },
]

function SecretInput({
  field,
  value,
  onChange,
}: {
  field: Field
  value: Secret
  onChange: (s: Secret) => void
}) {
  const [shown, setShown] = useState(false)
  const id = `cert-${field.key}`
  return (
    <div className="space-y-2">
      <span id={`${id}-label`} className="block text-sm font-medium">
        {field.label}
      </span>
      {value.state === 'set' ? (
        <div className="flex items-center gap-2 text-sm">
          <span>Set.</span>
          <button
            type="button"
            className="btn btn-line"
            onClick={() => onChange({ state: 'replace', value: '' })}
          >
            Replace
          </button>
        </div>
      ) : (
        <>
          <div className="flex gap-2">
            <Input
              id={id}
              aria-labelledby={`${id}-label`}
              type={shown ? 'text' : 'password'}
              autoComplete="new-password"
              data-1p-ignore
              data-lpignore="true"
              spellCheck={false}
              className="font-mono"
              value={value.value}
              onChange={(e) => onChange({ ...value, value: e.target.value })}
              aria-describedby={`${id}-help`}
            />
            <button
              type="button"
              className="btn btn-line shrink-0"
              aria-pressed={shown}
              onClick={() => setShown((s) => !s)}
            >
              {shown ? 'Hide' : 'Show'}
              <span className="sr-only"> the {field.label.toLowerCase()}</span>
            </button>
          </div>
          {value.state === 'replace' && (
            <button
              type="button"
              className="btn btn-line"
              onClick={() => onChange({ state: 'set' })}
            >
              Keep the old one
            </button>
          )}
          <p id={`${id}-help`} className="text-sm text-muted-foreground">
            {SECRET_HELP}
          </p>
        </>
      )}
    </div>
  )
}

function ProviderField({
  field,
  form,
  set,
  problem,
}: {
  field: Field
  form: CertForm
  set: (f: CertForm) => void
  problem?: string
}) {
  const id = `cert-${field.key}`
  if (field.secret)
    return (
      <div className="space-y-1">
        <SecretInput
          field={field}
          value={form.secrets[field.key] ?? { state: 'new', value: '' }}
          onChange={(s) => set({ ...form, secrets: { ...form.secrets, [field.key]: s } })}
        />
        {problem && <p className="text-sm">{problem}</p>}
      </div>
    )
  return (
    <div className="space-y-2">
      <span id={`${id}-label`} className="block text-sm font-medium">
        {field.label}
      </span>
      {field.choices ? (
        <select
          id={id}
          aria-labelledby={`${id}-label`}
          className="field"
          value={form.values[field.key] ?? ''}
          onChange={(e) =>
            set({ ...form, values: { ...form.values, [field.key]: e.target.value } })
          }
        >
          {field.choices.map((c) => (
            <option key={c.value} value={c.value}>
              {c.label}
            </option>
          ))}
        </select>
      ) : (
        <Input
          id={id}
          aria-labelledby={`${id}-label`}
          className="font-mono"
          autoComplete="off"
          spellCheck={false}
          value={form.values[field.key] ?? ''}
          onChange={(e) =>
            set({ ...form, values: { ...form.values, [field.key]: e.target.value } })
          }
          aria-describedby={field.help ? `${id}-help` : undefined}
        />
      )}
      {field.help && (
        <p id={`${id}-help`} className="text-sm text-muted-foreground">
          {field.help}
        </p>
      )}
      {problem && <p className="text-sm">{problem}</p>}
    </div>
  )
}

function ProviderHelp({ form }: { form: CertForm }) {
  const [copied, setCopied] = useState('')
  if (form.provider === 'cloudflare')
    return (
      <p className="text-sm text-muted-foreground">
        Make a token in Cloudflare's dashboard with these permissions for this domain's zone:{' '}
        {CLOUDFLARE_PERMISSIONS.map((p, i) => (
          <span key={p}>
            <span className="whitespace-nowrap font-mono text-ink">{p}</span>
            {i < CLOUDFLARE_PERMISSIONS.length - 1 ? ' and ' : '. '}
          </span>
        ))}
        <a
          href={CLOUDFLARE_TOKEN_DOCS}
          target="_blank"
          rel="noopener noreferrer"
          className="text-ink underline decoration-ink-2 underline-offset-4 hover:decoration-ink"
        >
          Cloudflare's page on API tokens
        </a>
      </p>
    )
  if (form.provider === 'route53') {
    const zone = form.values.AWS_HOSTED_ZONE_ID ?? ''
    const policy = route53Policy(form.domain, zone)
    return (
      <details className="text-sm">
        <summary className="cursor-pointer underline decoration-ink-2 underline-offset-4">
          The permissions this key needs
        </summary>
        <div className="mt-2 space-y-2">
          {!zone.trim() && (
            <p className="text-muted-foreground">
              Put your hosted zone's ID in place of{' '}
              <span className="font-mono">Z11111112222222333333</span>.
            </p>
          )}
          <pre className="max-h-64 overflow-auto border border-rule p-3 font-mono text-xs">
            {policy}
          </pre>
          <div className="flex items-center gap-2">
            <button
              type="button"
              className="btn btn-line"
              onClick={async () => {
                try {
                  await navigator.clipboard.writeText(policy)
                  setCopied('Copied')
                } catch {
                  setCopied('Not copied: select the text and copy it.')
                }
              }}
            >
              Copy
            </button>
            <span aria-live="polite">{copied}</span>
          </div>
        </div>
      </details>
    )
  }
  return null
}

export function CertificateFields({
  form,
  set,
  problems,
}: {
  form: CertForm
  set: (f: CertForm) => void
  problems: Record<string, string>
}) {
  return (
    <div className="space-y-4">
      <fieldset>
        <legend id="cert-method-label" className="mb-2 text-sm font-medium">
          Certificate method
        </legend>
        <div
          role="radiogroup"
          aria-labelledby="cert-method-label"
          className="divide-y divide-rule border-y border-rule"
        >
          {METHODS.map((m) => (
            <label
              key={m.value}
              className={`relative flex cursor-pointer items-start gap-3 py-3 pl-3 ${
                form.method === m.value
                  ? 'before:absolute before:inset-y-1 before:left-0 before:w-[2px] before:bg-ink'
                  : ''
              }`}
            >
              <input
                type="radio"
                name="cert-method"
                className="mt-1 h-4 w-4"
                checked={form.method === m.value}
                onChange={() => set({ ...form, method: m.value })}
              />
              <span>
                <span className="block text-sm font-medium">{m.name}</span>
                <span className="block text-sm text-muted-foreground">{m.line}</span>
              </span>
            </label>
          ))}
        </div>
      </fieldset>

      <div className="space-y-2">
        <Label htmlFor="cert-domain">Domain</Label>
        <Input
          id="cert-domain"
          className="font-mono"
          autoComplete="off"
          spellCheck={false}
          value={form.domain}
          onChange={(e) => set({ ...form, domain: e.target.value })}
          aria-describedby="cert-domain-help"
        />
        <p id="cert-domain-help" className="text-sm text-muted-foreground">
          One name, such as nas.example.com. Wildcard names are not offered.
        </p>
        {problems.domain && <p className="text-sm">{problems.domain}</p>}
      </div>
      <div className="space-y-2">
        <Label htmlFor="cert-email">Email</Label>
        <Input
          id="cert-email"
          className="font-mono"
          autoComplete="email"
          value={form.email}
          onChange={(e) => set({ ...form, email: e.target.value })}
          aria-describedby="cert-email-help"
        />
        <p id="cert-email-help" className="text-sm text-muted-foreground">
          Let's Encrypt keeps it with nOS's account, for registration and recovery. It sends no
          expiry reminders; nOS renews the certificate itself.
        </p>
        {problems.email && <p className="text-sm">{problems.email}</p>}
      </div>

      {form.method === 'dns_01' && (
        <>
          <div className="space-y-2">
            <Label htmlFor="cert-provider">DNS provider</Label>
            <select
              id="cert-provider"
              className="field"
              value={form.provider}
              onChange={(e) => set(withProvider(form, e.target.value as Provider))}
            >
              {PROVIDERS.map((p) => (
                <option key={p.value} value={p.value}>
                  {p.label}
                </option>
              ))}
            </select>
          </div>
          {FIELDS[form.provider].map((f) => (
            <ProviderField
              key={`${form.provider}-${f.key}`}
              field={f}
              form={form}
              set={set}
              problem={problems[f.key]}
            />
          ))}
          <ProviderHelp form={form} />
          <div className="space-y-1">
            <label className="flex items-start gap-2 text-sm">
              <input
                type="checkbox"
                className="mt-0.5"
                checked={form.staging}
                onChange={(e) => set({ ...form, staging: e.target.checked })}
              />
              Use Let's Encrypt's staging service
            </label>
            <p className="pl-6 text-sm text-muted-foreground">
              For a trial. Browsers do not trust its certificates, and its rate limits are higher.
              Untick it for the real certificate.
            </p>
          </div>
        </>
      )}
    </div>
  )
}
