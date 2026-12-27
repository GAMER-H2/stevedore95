// The clock in the taskbar. Times are already shifted into the server's zone, so they are printed as UTC.
import { locale as own } from './i18n'

const part = (at: Date, o: Intl.DateTimeFormatOptions, locale = own) => at.toLocaleDateString(locale, { timeZone: 'UTC', ...o })

export const dateStyles: Record<string, Intl.DateTimeFormatOptions | null> = {
  none: null,
  day: { weekday: 'short' },
  numbers: { dateStyle: 'short' },
  date: { day: 'numeric', month: 'short' },
  dayNumbers: { weekday: 'short', day: '2-digit', month: '2-digit' },
  dayDate: { weekday: 'short', day: 'numeric', month: 'short' },
  dayDateYear: { weekday: 'short', day: 'numeric', month: 'short', year: 'numeric' },
  full: { dateStyle: 'full' },
}

export const dateText = (at: Date, style: string, locale?: string) => (dateStyles[style] ? part(at, dateStyles[style], locale) : '')

export const timeText = (at: Date, seconds: boolean, h24: boolean, locale = own) =>
  at.toLocaleTimeString(locale, { timeZone: 'UTC', hour: '2-digit', minute: '2-digit', ...(seconds && { second: '2-digit' }), hourCycle: h24 ? 'h23' : 'h12' })
