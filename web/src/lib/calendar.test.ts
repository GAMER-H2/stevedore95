import { expect, test } from 'vitest'
import { apart, month, utc, weekStart, zoneOffset, zones } from './calendar'

const iso = (d: Date) => d.toISOString().slice(0, 10)

test('a month starts on the first day of the week', () => {
  const dec = month(2026, 11, 1).map(iso)
  expect([dec[0], dec[1], dec.length]).toEqual(['2026-11-30', '2026-12-01', 42])
  expect(iso(month(2026, 11, 0)[0]!)).toBe('2026-11-29')
  expect(iso(month(2026, 1, 0)[0]!)).toBe('2026-02-01') // starts on a Sunday
  expect(month(2028, 1, 1).map(iso)).toContain('2028-02-29')
  for (let m = 0; m < 12; m++) expect(month(2026, m, 1).filter((d) => d.getUTCMonth() === m).length).toBe(new Date(2026, m + 1, 0).getDate())
})
test('the week starts where the user expects it', () => {
  expect(weekStart('en-US')).toBe(0)
  expect(weekStart('en-GB')).toBe(1)
})
test('time zones, with summer time', () => {
  const winter = Date.UTC(2026, 0, 1), summer = Date.UTC(2026, 6, 1, 12, 0, 0, 500)
  expect([zoneOffset(winter, 'Europe/London'), zoneOffset(summer, 'Europe/London')]).toEqual([0, 3600])
  expect(zoneOffset(winter, 'America/New_York')).toBe(-5 * 3600)
  expect(zoneOffset(winter, 'Asia/Kolkata') ?? zoneOffset(winter, 'Asia/Calcutta')).toBe(5.5 * 3600)
  expect(zoneOffset(winter, 'Nowhere/Land')).toBeUndefined()
})
test('texts', () => {
  expect([0, 3600, -12600, 20700].map(utc)).toEqual(['UTC', 'UTC+1', 'UTC-3:30', 'UTC+5:45'])
  expect([0, 3600, -7200, 19800, -1800].map(apart)).toEqual(['same time', '1 hour ahead', '2 hours behind', '5 hours 30 min ahead', '30 min behind'])
})
test('zones are sorted by part of the world', () => {
  const all = new Map(zones())
  expect(all.get('Europe')).toContainEqual(['Europe/London', 'London'])
  expect(all.get('America')).toContainEqual(['America/New_York', 'New York'])
})
