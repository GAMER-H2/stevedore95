import { locale, t } from './i18n'
import type { Container, WebLink } from './types'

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

/** Large numbers in a few letters, such as 1.2M. */
export const count = (n: number) => new Intl.NumberFormat(locale, { notation: 'compact', maximumFractionDigits: 1 }).format(n)

/** Where a page of an app is, the default one or another, seen from the address the browser is already using. */
export function webUrl(c: Container, host: string, w: WebLink | undefined = c.web): string | null {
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

/** Moves icons together. They stay on the grid, and icons that were in the way take the places left free. */
export function moveIcons(cells: Record<string, Cell>, ids: string[], by: Cell, cols: number, rows: number): Record<string, Cell> {
  const from = ids.map((i) => cells[i]!)
  const fit = (n: number, axis: 0 | 1, size: number) => Math.max(-Math.min(...from.map((c) => c[axis])), Math.min(size - 1 - Math.max(...from.map((c) => c[axis])), n))
  const dx = fit(by[0], 0, cols), dy = fit(by[1], 1, rows)
  const to = from.map(([x, y]): Cell => [x + dx, y + dy])
  const taken = new Set(to.map(String)), free = from.filter((c) => !taken.has(String(c)))
  const out = { ...cells }
  ids.forEach((id, i) => (out[id] = to[i]!))
  for (const [id, c] of Object.entries(cells)) if (!ids.includes(id) && taken.has(String(c))) out[id] = free.shift()!
  return out
}
/** Places for new icons: the wanted one, or the next free ones after it. */
export function newPlaces(cells: Record<string, Cell>, ids: string[], at: Cell, cols: number, rows: number): Record<string, Cell> {
  const taken = new Set(Object.entries(cells).filter(([id]) => !ids.includes(id)).map(([, c]) => String(c)))
  const out: Record<string, Cell> = {}, all = cols * rows, start = Math.max(0, Math.min(cols - 1, at[0])) * rows + Math.max(0, Math.min(rows - 1, at[1]))
  let n = 0
  for (const id of ids) {
    let c: Cell
    do c = [Math.floor(((start + n) % all) / rows), (start + n) % rows]
    while (n++ < all && taken.has(String(c)))
    if (n > all) break // full: the rest goes wherever layout puts it
    out[id] = c
  }
  return out
}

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

/** The order of names, with 2 before 10. */
export const byName = new Intl.Collator(undefined, { numeric: true, sensitivity: 'base' }).compare
