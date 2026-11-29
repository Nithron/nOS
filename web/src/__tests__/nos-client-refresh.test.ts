import { describe, it, expect, beforeEach, vi } from 'vitest'
import axios, { AxiosError, type AxiosResponse, type InternalAxiosRequestConfig } from 'axios'

// The real nos-client against a fake transport: each test says how nosd
// answers each path. The adapter is set on axios' defaults before the
// client module creates its instance.
type Answer = { status: number; data?: unknown; headers?: Record<string, string> }
let answers: Record<string, Answer[]> = {}
let calls: string[] = []

function respond(config: InternalAxiosRequestConfig): Promise<AxiosResponse> {
  const key = `${(config.method || 'get').toUpperCase()} ${config.url}`
  calls.push(key)
  const queue = answers[key]
  const answer = queue && queue.length > 1 ? queue.shift()! : queue?.[0] ?? { status: 404 }
  const response: AxiosResponse = {
    status: answer.status,
    statusText: '',
    data: answer.data ?? {},
    headers: { 'content-type': 'application/json', ...answer.headers },
    config,
  }
  if (answer.status >= 400) {
    return Promise.reject(new AxiosError('Request failed', 'ERR_BAD_RESPONSE', config, null, response))
  }
  return Promise.resolve(response)
}
axios.defaults.adapter = respond as never

const { http } = await import('../lib/nos-client')

// A promise that settles in time, or a failure that names the hang.
function settles<T>(p: Promise<T>, ms = 1000): Promise<T> {
  return Promise.race([
    p,
    new Promise<T>((_, reject) => setTimeout(() => reject(new Error(`still pending after ${ms} ms`)), ms)),
  ])
}

const unauthorized = { status: 401, data: { error: { code: 'auth.unauthorized', message: 'Sign in' } } }

beforeEach(() => {
  answers = {}
  calls = []
})

describe('nos-client on 401', () => {
  it('rejects a wrong password at once, without trying a refresh', async () => {
    answers['POST /v1/auth/login'] = [{ status: 401, data: { error: { code: 'auth.invalid', message: 'Wrong username or password' } } }]
    await expect(settles(http.auth.login({ username: 'admin', password: 'wrong' }))).rejects.toMatchObject({ status: 401 })
    expect(calls).toEqual(['POST /v1/auth/login'])
  })

  it('rejects when signed out: the refresh is refused and nothing waits forever', async () => {
    answers['GET /v1/auth/session'] = [unauthorized]
    answers['POST /v1/auth/refresh'] = [unauthorized]
    await expect(settles(http.auth.session())).rejects.toMatchObject({ status: 401 })
    expect(calls).toEqual(['GET /v1/auth/session', 'POST /v1/auth/refresh'])
  })

  it('refreshes an expired session once and replays the request', async () => {
    answers['GET /v1/auth/session'] = [unauthorized, { status: 200, data: { user: { username: 'admin' } } }]
    answers['POST /v1/auth/refresh'] = [{ status: 200 }]
    await expect(settles(http.auth.session())).resolves.toMatchObject({ user: { username: 'admin' } })
    expect(calls).toEqual(['GET /v1/auth/session', 'POST /v1/auth/refresh', 'GET /v1/auth/session'])
  })

  it('shares one refresh between requests that fail together', async () => {
    answers['GET /v1/auth/session'] = [unauthorized, { status: 200, data: { ok: 1 } }]
    answers['GET /v1/pools'] = [unauthorized, { status: 200, data: [] }]
    answers['POST /v1/auth/refresh'] = [{ status: 200 }]
    await settles(Promise.all([http.auth.session(), http.pools.list()]))
    expect(calls.filter((c) => c === 'POST /v1/auth/refresh')).toHaveLength(1)
  })

  it('gives up when the replayed request is refused again', async () => {
    answers['GET /v1/auth/session'] = [unauthorized]
    answers['POST /v1/auth/refresh'] = [{ status: 200 }]
    await expect(settles(http.auth.session())).rejects.toMatchObject({ status: 401 })
    expect(calls.filter((c) => c === 'POST /v1/auth/refresh')).toHaveLength(1)
  })

  it('a later request may refresh again after a failed refresh', async () => {
    answers['GET /v1/auth/session'] = [unauthorized]
    answers['POST /v1/auth/refresh'] = [unauthorized]
    await expect(settles(http.auth.session())).rejects.toMatchObject({ status: 401 })
    answers['GET /v1/auth/session'] = [unauthorized, { status: 200, data: { ok: 1 } }]
    answers['POST /v1/auth/refresh'] = [{ status: 200 }]
    await expect(settles(http.auth.session())).resolves.toMatchObject({ ok: 1 })
  })
})

vi.setConfig({ testTimeout: 5000 })

describe('nos-client sign-in errors', () => {
  it('passes the wait from Retry-After on 429', async () => {
    answers['POST /v1/auth/login'] = [{ status: 429, data: { error: { code: 'rate.limited' } }, headers: { 'retry-after': '42' } }]
    await expect(settles(http.auth.login({ username: 'admin', password: 'x' }))).rejects.toMatchObject({ status: 429, retryAfterSec: 42 })
  })

  it('keeps the code that asks for a two-factor code', async () => {
    answers['POST /v1/auth/login'] = [{ status: 401, data: { error: { code: 'auth.totp.required', message: 'Two-factor code required' } } }]
    await expect(settles(http.auth.login({ username: 'admin', password: 'right' }))).rejects.toMatchObject({ status: 401, code: 'auth.totp.required' })
    expect(calls).toEqual(['POST /v1/auth/login'])
  })

  it('keeps setup.required', async () => {
    answers['POST /v1/auth/login'] = [{ status: 403, data: { error: { code: 'setup.required', message: 'System setup required' } } }]
    await expect(settles(http.auth.login({ username: 'a', password: 'b' }))).rejects.toMatchObject({ status: 403, code: 'setup.required' })
  })
})
