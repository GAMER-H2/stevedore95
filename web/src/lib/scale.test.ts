import { expect, test } from 'vitest'
import { fit, iconFit } from './scale'

test('keeps the normal size as it is', () => {
  expect(fit(1, 1, false)).toEqual({ u: 1, em: 11 })
  expect(fit(2, 1, false)).toEqual({ u: 2, em: 11 })
  expect(fit(0.8, 1, false).u).toBe(1)
})
test('sizes in between have a font of whole pixels', () => {
  for (let r = 1; r < 3; r += 0.05) {
    const { u, em } = fit(r, 1, false)
    expect(Math.abs(u - r)).toBeLessThan(0.3)
    expect(em === 11 ? u % 1 : u * 11 - em).toBeCloseTo(0)
  }
  expect(fit(1.2, 1, false).em).toBe(13)
  expect(fit(1, 1.5, false).em).toBeGreaterThan(15)
})
test('zooming in never makes things smaller', () => {
  let last = 0
  for (let r = 0.5; r < 6; r += 0.05) {
    const { u } = fit(r, 1, false)
    expect(u).toBeGreaterThanOrEqual(last)
    last = u
  }
})
test('phones keep their own size', () => expect(fit(2.625, 1, true)).toEqual({ u: 2.625, em: 11 }))
test('icons use whole multiples when one is close', () => {
  expect(iconFit(16, 1)).toEqual({ art: 16, px: 16, sharp: true })
  expect(iconFit(16, 13 / 11)).toEqual({ art: 16, px: 16, sharp: true })
  expect(iconFit(16, 2)).toEqual({ art: 16, px: 32, sharp: true })
  expect(iconFit(32, 2)).toEqual({ art: 32, px: 64, sharp: true })
  expect(iconFit(32, 16 / 11).sharp).toBe(false)
})
