import { expect, test } from 'vitest'
import { ofCharacter, pointerName, symbol, type Key } from './gui-keys'

const key = (key: string, more: Partial<Key> = {}): Key => ({ key, code: '', ctrlKey: false, altKey: false, metaKey: false, ...more })

test('keys become X11 numbers', () => {
  expect(symbol(key('a'))).toBe(0x61)
  expect(symbol(key('ß'))).toBe(0xdf)
  expect(symbol(key('€'))).toBe(0x10020ac)
  expect(symbol(key('😀'))).toBe(0x101f600)
  expect(symbol(key('F1'))).toBe(0xffbe)
  expect(symbol(key('F12'))).toBe(0xffc9)
  expect(symbol(key('Shift', { location: 2 }))).toBe(0xffe2)
  expect(symbol(key('Dead'))).toBe(0)
  expect(symbol(key('AudioVolumeUp'))).toBe(0)
  expect(ofCharacter('\n')).toBe(0)
})
test('shortcuts work with other alphabets', () => {
  expect(symbol(key('с', { code: 'KeyC', ctrlKey: true }))).toBe(0x63)
  expect(symbol(key('с', { code: 'KeyC' }))).toBe(0x1000441)
})
test('a Mac uses Command as Ctrl and Option for characters', () => {
  expect(symbol(key('Meta'), true)).toBe(0xffe3)
  expect(symbol(key('Meta'))).toBe(0)
  expect(symbol(key('Alt'), true)).toBe(0)
  expect(symbol(key('å', { code: 'KeyA', altKey: true }), true)).toBe(0xe5)
})
test('mouse pointers', () => {
  expect(pointerName('xterm')).toBe('text')
  expect(pointerName('col-resize')).toBe('col-resize')
})
