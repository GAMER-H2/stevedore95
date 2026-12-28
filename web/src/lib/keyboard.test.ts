import { expect, test } from 'vitest'
import { keyFor, named, withSuper } from './keyboard'

const none = { ctrlKey: false, altKey: false, shiftKey: false, metaKey: true }

test('characters have the key of an American keyboard', () => {
  expect(keyFor('c')).toEqual({ key: 'c', code: 'KeyC', keyCode: 67, shiftKey: false })
  expect(keyFor('C')).toMatchObject({ code: 'KeyC', shiftKey: true })
  expect(keyFor('0')).toMatchObject({ code: 'Digit0', keyCode: 48, shiftKey: false })
  expect(keyFor('@')).toMatchObject({ code: 'Digit2', keyCode: 50, shiftKey: true })
  expect(keyFor('[')).toMatchObject({ code: 'BracketLeft', keyCode: 219, shiftKey: false })
  expect(keyFor('_')).toMatchObject({ code: 'Minus', shiftKey: true })
  expect(keyFor('\r')).toMatchObject({ key: 'Enter', keyCode: 13 })
  for (const c of ['é', '日', '', '\x1b']) expect(keyFor(c)).toBeUndefined()
})
test('keys by name', () => {
  expect(named('F1').keyCode).toBe(112)
  expect(named('F12').keyCode).toBe(123)
  expect(named('ArrowUp').keyCode).toBe(38)
})
test('Super is told to programs in the terminal', () => {
  expect(withSuper({ ...none, key: 'ArrowUp' })).toBe('\x1b[1;9A')
  expect(withSuper({ ...none, ctrlKey: true, shiftKey: true, key: 'Delete' })).toBe('\x1b[3;14~')
  expect(withSuper({ ...none, key: 'F5' })).toBe('\x1b[15;9~')
  expect(withSuper({ ...none, key: 'a' })).toBe('')
})
