import { expect, test } from 'vitest'
import { layouts, type Choice } from './layouts'

const TB = 1e12
const d = (name: string, tb: number, mount?: string): Choice => ({ name, size: tb * TB, mount })

test('merging keeps files and adds up the space', () => {
  const [l] = layouts([d('sda', 3, '/mnt/a'), d('sdb', 8, '/mnt/b'), d('sdc', 4)], 'space')
  expect(l).toMatchObject({ id: 'merge', usable: 15 * TB, survives: 0, erase: ['sdc'] })
  expect(l!.why).toBeUndefined()
})

test('the biggest empty disk protects the others', () => {
  const [l] = layouts([d('sda', 3, '/mnt/a'), d('sdb', 4), d('sdc', 8)], 'media')
  expect(l!.parity.map((x) => x.name)).toEqual(['sdc'])
  expect(l).toMatchObject({ usable: 7 * TB, survives: 1, erase: ['sdb', 'sdc'] })
  expect(l!.why).toBeUndefined()
})

test('a disk with files is never chosen for protection', () => {
  expect(layouts([d('sda', 3), d('sdb', 8, '/mnt/b')], 'media')[0]!.why).toMatch(/at least as big/)
  expect(layouts([d('sda', 3, '/mnt/a'), d('sdb', 8, '/mnt/b')], 'media')[0]!.why).toMatch(/empty disk/)
})

test('RAID counts the smallest disk and refuses to erase files', () => {
  expect(layouts([d('sda', 4), d('sdb', 3)], 'always')[0]).toMatchObject({ id: 'raid1', usable: 3 * TB, survives: 1 })
  const four = layouts([d('a', 4), d('b', 4), d('c', 4), d('e', 4)], 'always')
  expect(four.map((l) => [l.id, l.usable / TB, l.survives])).toEqual([['raid6', 8, 2], ['raid5', 12, 1], ['raid10', 8, 1]])
  expect(layouts([d('sda', 4), d('sdb', 4, '/mnt/b')], 'always')[0]!.why).toMatch(/sdb should keep/)
  const five = layouts([d('a', 4), d('b', 4), d('c', 4), d('e', 4), d('f', 4)], 'always')
  expect(five.at(-1)).toMatchObject({ id: 'raid10', why: 'This needs an even number of disks.' })
})

test('two protection disks are offered from five disks on', () => {
  const l = layouts([1, 2, 3, 4, 5].map((n) => d('sd' + n, 4)), 'media')
  expect(l.map((x) => [x.id, x.usable / TB, x.survives])).toEqual([['snapraid', 16, 1], ['snapraid2', 12, 2]])
  expect(layouts([], 'space')).toEqual([])
})
