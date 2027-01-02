import { Text } from '@codemirror/state'
import { expect, test } from 'vitest'
import { difference } from './shared'

const text = (s: string) => Text.of(s.split('\n'))

test('the difference between two texts turns one into the other', () => {
  for (const [a, b] of [['', ''], ['', 'a'], ['a', ''], ['aaa', 'aa'], ['one\ntwo', 'one\n\ntwo'], ['abcabc', 'abc'], ['😀😁', '😀😀'], ['😀', '😁'], ['x😀y', 'xy'], ['😀😀', '😀']])
    expect(difference(text(a!), text(b!)).apply(text(a!)).toString(), `${a} > ${b}`).toBe(b)
})

test('only what changed is in it', () => {
  const list: unknown[] = []
  difference(text('one\ntwo\nthree'), text('one\n2\nthree')).iterChanges((...c) => list.push([c[0], c[1], c[4].toString()]))
  expect(list).toEqual([[4, 7, '2']])
})

test('never cuts an emoji in half', () => {
  difference(text('a😀b'), text('a😁b')).iterChanges((from, to, _, __, put) => expect([from, to, put.toString()]).toEqual([1, 3, '😁']))
})
