import { locale, t } from './i18n'
import type { Container } from './types'

export function bytes(n: number): string {
  if (n < 1024) return t`${Math.round(n)} bytes`
  const units = ['KB', 'MB', 'GB', 'TB', 'PB']
  let i = -1
  do {
    n /= 1024
    i++
  } while (n >= 1024 && i < units.length - 1)
  return `${n >= 100 ? Math.round(n) : n >= 10 ? n.toFixed(1) : n.toFixed(2)} ${units[i]}`
}

export const percent = (a: number, b: number) => (b > 0 ? Math.min(100, Math.round((a / b) * 100)) : 0)

export function duration(seconds: number): string {
  const d = Math.floor(seconds / 86400), h = Math.floor((seconds % 86400) / 3600), m = Math.floor((seconds % 3600) / 60)
  return d ? t`${d}d ${h}h` : h ? t`${h}h ${m}m` : t`${m}m`
}

export const date = (iso: string) =>
  new Date(iso).toLocaleString(locale, { dateStyle: 'short', timeStyle: 'short' })

/** Where an app's page is, seen from the address the browser is already using. */
export function webUrl(c: Container, host: string): string | null {
  const w = c.web
  if (!w) return null
  if (w.url) return w.url
  const path = w.path ? (w.path.startsWith('/') ? w.path : '/' + w.path) : '/'
  const at = !w.host ? host : w.host.includes(':') ? `[${w.host}]` : w.host
  return `${w.scheme ?? 'http'}://${at}:${w.port}${path}`
}

export const join = (dir: string, name: string) => (dir === '/' ? '/' + name : `${dir}/${name}`)
export const parent = (p: string) => p.slice(0, p.lastIndexOf('/')) || '/'
export const basename = (p: string) => p.slice(p.lastIndexOf('/') + 1) || '/'

const chars = 'ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz23456789'
export function password(length = 20): string {
  // crypto.getRandomValues also works on plain-HTTP pages. Rejection keeps it unbiased.
  const limit = 256 - (256 % chars.length)
  let out = ''
  while (out.length < length) for (const b of crypto.getRandomValues(new Uint8Array(32))) if (b < limit && out.length < length) out += chars[b % chars.length]
  return out
}

export type Cell = [number, number]

/**
 * Puts icons on the desktop grid. Saved places win; everything else fills the
 * first empty cell, top to bottom, then left to right.
 */
export function layout(ids: string[], saved: Record<string, Cell>, cols: number, rows: number): Record<string, Cell> {
  const taken = new Set<string>()
  const out: Record<string, Cell> = {}
  for (const id of ids) {
    const p = saved[id]
    if (p && p[0] >= 0 && p[1] >= 0 && p[0] < cols && p[1] < rows && !taken.has(p.join())) {
      out[id] = p
      taken.add(p.join())
    }
  }
  let n = 0
  for (const id of ids) {
    if (out[id]) continue
    while (taken.has([Math.floor(n / rows), n % rows].join())) n++
    out[id] = [Math.floor(n / rows), n % rows]
    n++
  }
  return out
}
