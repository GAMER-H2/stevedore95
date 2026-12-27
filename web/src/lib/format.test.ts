import { expect, test } from 'vitest'
import { bytes, layout, parent, password, webUrl } from './format'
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
