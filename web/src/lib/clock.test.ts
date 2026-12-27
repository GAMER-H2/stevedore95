import { expect, test } from 'vitest'
import { dateStyles, dateText, timeText } from './clock'

const at = new Date('2026-12-27T00:05:09Z')

test('time with and without seconds', () => {
  expect(timeText(at, false, true, 'en-GB')).toBe('00:05')
  expect(timeText(at, true, true, 'en-GB')).toBe('00:05:09')
  expect(timeText(at, true, false, 'en-US')).toMatch(/^12:05:09.AM$/)
})

test('every way to show the date', () => {
  const all = Object.keys(dateStyles).map((s) => dateText(at, s, 'en-GB').replace(',', ''))
  expect(all).toEqual(['', 'Sun', '27/12/2026', '27 Dec', 'Sun 27/12', 'Sun 27 Dec', 'Sun 27 Dec 2026', 'Sunday 27 December 2026'])
  expect(dateText(at, 'unknown')).toBe('')
})
