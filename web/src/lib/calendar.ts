import { t } from './i18n'

// Dates for the Calendar. A day is a Date at midnight UTC, whatever zone it is shown for.
export const DAY = 86_400_000

/** The first day of the week where the user lives: 0 is Sunday. */
export function weekStart(locale = navigator.language): number {
  try {
    const l = new Intl.Locale(locale) as Intl.Locale & { getWeekInfo?: () => { firstDay: number }; weekInfo?: { firstDay: number } }
    const info = l.getWeekInfo?.() ?? l.weekInfo
    if (info) return info.firstDay % 7
    return ['US', 'CA', 'MX', 'BR', 'JP', 'KR', 'TW', 'IL', 'IN', 'ZA'].includes(l.maximize().region ?? '') ? 0 : 1
  } catch {
    return 1
  }
}

/** Six weeks with the whole month in them, so that every month is equally high. */
export function month(year: number, m: number, start: number): Date[] {
  const first = Date.UTC(year, m, 1)
  const before = (new Date(first).getUTCDay() - start + 7) % 7
  return Array.from({ length: 42 }, (_, i) => new Date(first + (i - before) * DAY))
}

/** Seconds that a time zone is ahead of UTC at a moment, or undefined if the browser doesn't know the zone. */
export function zoneOffset(at: number, zone: string): number | undefined {
  try {
    const f = new Intl.DateTimeFormat('en-US', { timeZone: zone, hourCycle: 'h23', year: 'numeric', month: 'numeric', day: 'numeric', hour: 'numeric', minute: 'numeric', second: 'numeric' })
    const v = Object.fromEntries(f.formatToParts(at).map((p) => [p.type, Number(p.value)]))
    return Math.round((Date.UTC(v.year!, v.month! - 1, v.day, v.hour, v.minute, v.second) - Math.floor(at / 1000) * 1000) / 1000)
  } catch {
    return undefined
  }
}

const hm = (s: number) => [Math.floor(Math.abs(s) / 3600), Math.floor(Math.abs(s) / 60) % 60] as const

/** Such as UTC+5:30. */
export function utc(offset: number) {
  const [h, m] = hm(offset)
  return offset ? `UTC${offset < 0 ? '-' : '+'}${h}${m ? ':' + String(m).padStart(2, '0') : ''}` : 'UTC'
}
/** Such as "5 hours 30 min ahead". */
export function apart(seconds: number) {
  const [h, m] = hm(seconds)
  if (!h && !m) return t`same time`
  const by = [h && (h === 1 ? t`1 hour` : t`${h} hours`), m && t`${m} min`].filter(Boolean).join(' ')
  return seconds < 0 ? t`${by} behind` : t`${by} ahead`
}

/** Places by part of the world. */
export function zones(): [string, [zone: string, place: string][]][] {
  const out = new Map<string, [string, string][]>()
  for (const z of Intl.supportedValuesOf('timeZone')) {
    const [area, ...rest] = z.replaceAll('_', ' ').split('/')
    if (!rest.length || area === 'Etc') continue
    if (!out.has(area!)) out.set(area!, [])
    out.get(area!)!.push([z, rest.reverse().join(', ')])
  }
  for (const list of out.values()) list.sort((a, b) => a[1].localeCompare(b[1]))
  return [...out]
}
