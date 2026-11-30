import type { Level } from '../types'

let token = sessionStorage.getItem('fg-token') || ''
export function setToken(value: string) {
  token = value.trim()
  if (token) sessionStorage.setItem('fg-token', token)
  else sessionStorage.removeItem('fg-token')
}
export function socketProtocols() {
  if (!token) return ['fg.v1']
  const bytes = new TextEncoder().encode(token)
  const encoded = btoa(String.fromCharCode(...bytes)).replaceAll('+', '-').replaceAll('/', '_').replace(/=+$/, '')
  return ['fg.v1', 'fg.token.' + encoded]
}

export class APIError extends Error {
  status: number
  constructor(message: string, status: number) {
    super(message)
    this.status = status
  }
}

export async function api<T>(path: string, options?: RequestInit, format?: 'text'): Promise<T> {
  const headers = new Headers(options?.headers)
  if (token) headers.set('Authorization', 'Bearer ' + token)
  const response = await fetch('/api/v1' + path, { ...options, headers })
  if (response.ok && format === 'text') return await response.text() as T
  const body = await response.json().catch(() => ({}))
  if (!response.ok) throw new APIError(body.error || 'Request failed (' + response.status + ')', response.status)
  return body as T
}
export function post<T>(path: string, body?: unknown, method = 'POST') {
  return api<T>(path, { method, ...(body === undefined ? {} : { headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) }) })
}
export function query(values: Record<string, string | number | undefined>) {
  const params = new URLSearchParams()
  for (const [key, value] of Object.entries(values)) if (value !== undefined && value !== '') params.set(key, String(value))
  return '?' + params.toString()
}
export const levels: Level[] = ['LOW', 'MEDIUM', 'HIGH', 'CRITICAL']
export const colors: Record<Level, string> = { LOW: '#52806d', MEDIUM: '#597d9c', HIGH: '#b18147', CRITICAL: '#a94a59' }
export const integer = (n: number) => new Intl.NumberFormat('en-US').format(n)
export const compact = (n: number) => new Intl.NumberFormat('en-US', { notation: 'compact', maximumFractionDigits: 1 }).format(n)
export function money(n: number, currency: string, abbreviated = false) {
  try {
    const f = new Intl.NumberFormat('en-US', { style: 'currency', currency, ...(abbreviated ? { notation: 'compact', maximumFractionDigits: 1 } : {}) })
    const minorUnit = new Intl.NumberFormat('en-US', { style: 'currency', currency }).resolvedOptions().maximumFractionDigits ?? 2
    return f.format(n / 10 ** minorUnit)
  } catch { return integer(n) + ' ' + currency + ' minor units' }
}
export const clock = (value: string) => new Date(value).toLocaleTimeString('en-GB', { timeZone: 'UTC', hour12: false })
export const dateTime = (value: string) => new Date(value).toLocaleString('en-GB', { dateStyle: 'medium', timeStyle: 'medium', timeZone: 'UTC' }) + ' UTC'
export const human = (value: string) => value.replaceAll('_', ' ')
