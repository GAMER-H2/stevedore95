import { expect, test } from 'vitest'
import { dropped, foldersOf } from './upload'

const file = (name: string) => ({ isFile: true, name, file: (ok: (f: File) => void) => ok(new File(['x'], name)) })
const dir = (name: string, kids: unknown[]) => ({ isFile: false, name, createReader: () => ({ readEntries: (ok: (l: unknown[]) => void) => ok(kids.splice(0, 100)) }) })

test('a dropped folder is read completely, with empty folders', async () => {
  const many = Array.from({ length: 250 }, (_, i) => file(`${i}.jpg`))
  const items = [dir('Trip', [dir('day 1', many), dir('empty', [])]), file('note.txt')].map((e) => ({ kind: 'file', webkitGetAsEntry: () => e, getAsFile: () => null }))
  const list = await dropped({ items } as unknown as DataTransfer)
  expect(list.filter((f) => f.file).length).toBe(251)
  expect(list.at(-1)!.path).toBe('note.txt')
  expect(foldersOf(list)).toEqual(['Trip', 'Trip/day 1', 'Trip/empty'])
})

test('folders of picked files come parents first', () => {
  expect(foldersOf([{ path: 'a/b/c/x', file: new File([], 'x') }, { path: 'a/y', file: new File([], 'y') }, { path: 'z', file: new File([], 'z') }])).toEqual(['a', 'a/b', 'a/b/c'])
})
