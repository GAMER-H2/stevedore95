import { describe, expect, it, test } from 'vitest'
import { bytes, layout, moveIcons, newPlaces, parent, password, webUrl } from './format'
import type { Container } from './types'

test('layout keeps saved places and fills gaps', () => {
  expect(layout(['a', 'b', 'c'], { b: [0, 0] }, 4, 2)).toEqual({ b: [0, 0], a: [0, 1], c: [1, 0] })
  // Off-screen and clashing places fall back to the first free cell.
  expect(layout(['a', 'b', 'c'], { a: [9, 9], b: [0, 1], c: [0, 1] }, 4, 2)).toEqual({ b: [0, 1], a: [0, 0], c: [1, 0] })
})

test('webUrl uses the address the browser is on', () => {
  const c = (web: Container['web']) => ({ web }) as Container
  expect(webUrl(c({ scheme: 'http', port: 8096 }), 'server.lan')).toBe('http://server.lan:8096/')
  expect(webUrl(c({ port: 8085, host: '100.64.0.1' }), '192.168.0.2')).toBe('http://100.64.0.1:8085/')
  expect(webUrl(c({ scheme: 'https', port: 1, path: 'admin' }), '10.0.0.2')).toBe('https://10.0.0.2:1/admin')
  expect(webUrl(c({ url: 'https://tv.example' }), 'x')).toBe('https://tv.example')
  expect(webUrl(c(undefined), 'x')).toBeNull()
})

test('small helpers', () => {
  expect([bytes(0), bytes(1536), bytes(5e12)]).toEqual(['0 bytes', '1.50 KB', '4.55 TB'])
  expect([parent('/a/b'), parent('/a'), parent('/')]).toEqual(['/a', '/', '/'])
  expect(password()).toMatch(/^[A-Za-z2-9]{20}$/)
})

describe('places on the desktop', () => {
  const cells: Record<string, [number, number]> = { a: [0, 0], b: [0, 1], c: [0, 2], d: [1, 0] }
  it('swaps with what is in the way', () => {
    expect(moveIcons(cells, ['a'], [0, 2], 5, 4)).toEqual({ ...cells, a: [0, 2], c: [0, 0] })
    expect(moveIcons(cells, ['a', 'b'], [0, 1], 5, 4)).toEqual({ ...cells, a: [0, 1], b: [0, 2], c: [0, 0] })
  })
  it('keeps a group together at the edge', () => {
    expect(moveIcons(cells, ['a', 'd'], [9, -9], 5, 4)).toEqual({ ...cells, a: [3, 0], d: [4, 0] })
  })
  it('finds free places for new ones', () => {
    expect(newPlaces(cells, ['x', 'y'], [0, 1], 3, 4)).toEqual({ x: [0, 3], y: [1, 1] })
    expect(newPlaces({ a: [0, 0], b: [1, 0] }, ['x', 'y'], [1, 0], 3, 1)).toEqual({ x: [2, 0] })
  })
})
