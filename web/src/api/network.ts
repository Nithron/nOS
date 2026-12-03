/**
 * The network interfaces and changes to them (pre-v1 found 131). A change of
 * address waits 90 seconds to be kept: by the signed-in page that made it,
 * or at the new address with the one-time token the page made. Otherwise
 * nOS puts the previous settings back by itself.
 */
import http from '@/lib/nos-client'

export interface NetInterface {
  name: string
  type: string
  state: 'up' | 'down'
  mac_address: string
  mtu: number
  ipv4_address: string[] | null
  ipv6_address: string[] | null
  gateway?: string
  dns?: string[] | null
  dhcp: boolean
}

export interface InterfaceChange {
  dhcp: boolean
  ipv4_address?: string
  ipv4_gateway?: string
  dns?: string[]
  confirm_token: string
}

/** 202: the change waits to be kept. 200 {status:"ok"}: a stack without the wait. */
export interface ChangeAnswer {
  status: 'pending' | 'ok'
  interface?: string
  revert_at?: string
  confirm_token?: string
  ipv4_address?: string[]
}

export interface PendingChange {
  pending: boolean
  interface?: string
  revert_at?: string
}

export const networkKeys = {
  interfaces: ['network', 'interfaces'] as const,
  pending: ['network', 'pending'] as const,
}

export const listInterfaces = () =>
  http.get<{ interfaces: NetInterface[] }>('/v1/network/interfaces').then((r) => r.interfaces ?? [])

export const changeInterface = (name: string, change: InterfaceChange) =>
  http.post<ChangeAnswer>(`/v1/network/interfaces/${encodeURIComponent(name)}`, change)

export const pendingChange = () => http.get<PendingChange>('/v1/network/pending')

/** Keeps the waiting change for the signed-in admin. */
export const keepChange = () => http.post<{ status: string; interface: string }>('/v1/network/keep')

export const revertChange = () =>
  http.post<{ status: string; interface: string }>('/v1/network/revert')

/** Keeps the waiting change with the page's token: no session needed. */
export const keepWithToken = (token: string) =>
  http.post<{ status: string; interface: string }>('/v1/network-confirm', { token })

/** 32 random bytes, base64url: the token a change is kept with. */
export function newConfirmToken(): string {
  const bytes = new Uint8Array(32)
  crypto.getRandomValues(bytes)
  let s = ''
  bytes.forEach((b) => (s += String.fromCharCode(b)))
  return btoa(s).replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, '')
}

const OCTET = '(25[0-5]|2[0-4]\\d|1\\d\\d|[1-9]?\\d)'
const IPV4 = new RegExp(`^${OCTET}(\\.${OCTET}){3}$`)

export const isIPv4 = (s: string) => IPV4.test(s)

/** "192.168.1.50/24": an IPv4 address and a prefix of 1 to 32. */
export function isIPv4WithPrefix(s: string): boolean {
  const [ip, prefix, extra] = s.split('/')
  if (extra !== undefined || prefix === undefined || !/^\d{1,2}$/.test(prefix)) return false
  const n = Number(prefix)
  return isIPv4(ip) && n >= 1 && n <= 32
}

/** The address without its prefix. */
export const bareAddress = (s: string) => s.split('/')[0]

/** The address the browser reached nOS at, if it is one of the interface's. */
export function connectedThrough(iface: NetInterface): boolean {
  const host = window.location.hostname
  return (iface.ipv4_address ?? []).some((a) => bareAddress(a) === host)
}

/** The URL of the keep page at another address, on this page's scheme and port. */
export function keepPageURL(address: string, token: string): string {
  const { protocol, port } = window.location
  return `${protocol}//${bareAddress(address)}${port ? `:${port}` : ''}/network/keep#${token}`
}

/** The base URL of nOS at another address. */
export function addressURL(address: string): string {
  const { protocol, port } = window.location
  return `${protocol}//${bareAddress(address)}${port ? `:${port}` : ''}`
}

/** Seconds as m:ss. */
export function minutesSeconds(totalSeconds: number): string {
  const s = Math.max(0, Math.ceil(totalSeconds))
  return `${Math.floor(s / 60)}:${String(s % 60).padStart(2, '0')}`
}
