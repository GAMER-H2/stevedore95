import { expect, test } from 'vitest'
import { GAP, flip, grow, ids, insert, layout, moveEdge, neighbour, remove, swap, type Tree } from './tiling'

const area = { x: 0, y: 0, w: 1204, h: 804 }
const build = (n: number) => {
  let t: Tree | null = null
  for (let i = 1; i <= n; i++) t = insert(t, i, i - 1, area)
  return t!
}
const fills = (t: Tree) => {
  const r = [...layout(t, area).values()]
  for (const [i, a] of r.entries()) for (const b of r.slice(i + 1)) expect(a.x + a.w <= b.x || b.x + b.w <= a.x || a.y + a.h <= b.y || b.y + b.h <= a.y).toBe(true)
  expect(Math.max(...r.map((a) => a.x + a.w))).toBe(area.w)
  expect(Math.max(...r.map((a) => a.y + a.h))).toBe(area.h)
}

test('new windows split the focused one along its longer side', () => {
  const r = layout(build(3), area)
  expect(r.get(1)).toEqual({ x: 0, y: 0, w: 600, h: 804 })
  expect(r.get(2)).toEqual({ x: 604, y: 0, w: 600, h: 400 })
  expect(r.get(3)).toEqual({ x: 604, y: 404, w: 600, h: 400 })
  fills(build(6))
})

test('falls back to the largest window, then to no room', () => {
  let t: Tree | null = build(1), n = 1
  for (;;) {
    const next = insert(t, n + 1, 1, area)
    if (!next) break
    t = next
    n++
  }
  expect(n).toBeGreaterThan(5)
  expect(n).toBeLessThan(40)
  fills(t!)
})

test('closing gives the space to the neighbour', () => {
  expect(layout(remove(build(3), 3), area).get(2)!.h).toBe(804)
  expect(remove(build(1), 1)).toBeNull()
  expect(ids(remove(build(4), 1))).toEqual([2, 3, 4])
})

test('swap, flip and grow', () => {
  expect(layout(swap(build(3), 1, 3), area).get(3)!.h).toBe(804)
  expect(layout(flip(build(2), 1), area).get(1)).toEqual({ x: 0, y: 0, w: 1204, h: 400 })
  expect(layout(grow(build(2), 2, 0.1), area).get(2)!.w).toBe(720)
  let t = build(2)
  for (let i = 0; i < 50; i++) t = grow(t, 1, 0.1)
  expect(layout(t, area).get(2)!.w).toBeGreaterThan(150)
})

test('dragging an edge moves the nearest matching split', () => {
  const t = build(3)
  expect(layout(moveEdge(t, 3, 'up', -100, area), area).get(3)!.h).toBe(500)
  const r = layout(moveEdge(t, 3, 'left', -100, area), area)
  expect([r.get(1)!.w, r.get(2)!.w, r.get(3)!.w]).toEqual([500, 700, 700])
  expect(moveEdge(t, 3, 'right', 50, area)).toBe(t) // the screen edge
  expect(layout(moveEdge(t, 1, 'right', 5000, area), area).get(2)!.w).toBeGreaterThanOrEqual(220 - GAP)
})

test('neighbours', () => {
  const r = layout(build(3), area)
  expect(neighbour(r, 1, 'right')).toBeDefined()
  expect(neighbour(r, 3, 'up')).toBe(2)
  expect(neighbour(r, 2, 'left')).toBe(1)
  expect(neighbour(r, 1, 'left')).toBeUndefined()
})
