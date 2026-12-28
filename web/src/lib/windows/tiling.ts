// Auto-tiling: windows are the leaves of a tree, and every branch is a split.
// All functions return a new tree and never change the one they are given.
export interface Rect { x: number; y: number; w: number; h: number }
export type Side = 'left' | 'right' | 'up' | 'down'
export type Tree = { id: number } | { dir: 'row' | 'column'; ratio: number; a: Tree; b: Tree }

export const GAP = 4
const MIN_W = 220, MIN_H = 130

const clamp = (n: number, lo: number, hi: number) => Math.max(lo, Math.min(hi, n))
export const ids = (t: Tree | null): number[] => (!t ? [] : 'id' in t ? [t.id] : [...ids(t.a), ...ids(t.b)])
const has = (t: Tree, id: number): boolean => ('id' in t ? t.id === id : has(t.a, id) || has(t.b, id))

function halves(t: Exclude<Tree, { id: number }>, r: Rect): [Rect, Rect] {
  if (t.dir === 'row') {
    const w = Math.round((r.w - GAP) * t.ratio)
    return [{ ...r, w }, { ...r, x: r.x + w + GAP, w: r.w - GAP - w }]
  }
  const h = Math.round((r.h - GAP) * t.ratio)
  return [{ ...r, h }, { ...r, y: r.y + h + GAP, h: r.h - GAP - h }]
}

export function layout(t: Tree | null, area: Rect): Map<number, Rect> {
  if (!t) return new Map()
  if ('id' in t) return new Map([[t.id, area]])
  const [a, b] = halves(t, area)
  return new Map([...layout(t.a, a), ...layout(t.b, b)])
}

/** Splits the focused window in half along its longer side. Returns null if nothing has room. */
export function insert(t: Tree | null, id: number, focused: number, area: Rect): Tree | null {
  if (!t) return { id }
  const roomy = ({ w, h }: Rect) => (w >= h ? (w - GAP) / 2 >= MIN_W && h >= MIN_H : (h - GAP) / 2 >= MIN_H && w >= MIN_W)
  const rects = [...layout(t, area)]
  const at = rects.find(([k, r]) => k === focused && roomy(r)) ?? rects.filter(([, r]) => roomy(r)).sort(([, p], [, q]) => q.w * q.h - p.w * p.h)[0]
  if (!at) return null
  return replace(t, at[0], { dir: at[1].w >= at[1].h ? 'row' : 'column', ratio: 0.5, a: { id: at[0] }, b: { id } })
}

function replace(t: Tree, id: number, by: Tree): Tree {
  if ('id' in t) return t.id === id ? by : t
  return { ...t, a: replace(t.a, id, by), b: replace(t.b, id, by) }
}

/** Takes a window out; its neighbour gets the space. */
export function remove(t: Tree | null, id: number): Tree | null {
  if (!t) return null
  if ('id' in t) return t.id === id ? null : t
  const a = remove(t.a, id), b = remove(t.b, id)
  return a && b ? { ...t, a, b } : (a ?? b)
}

export function swap(t: Tree, x: number, y: number): Tree {
  if ('id' in t) return { id: t.id === x ? y : t.id === y ? x : t.id }
  return { ...t, a: swap(t.a, x, y), b: swap(t.b, x, y) }
}

/** Moves one edge of a window by some pixels. The nearest split with that edge gives way. */
export function moveEdge(t: Tree, id: number, side: Side, px: number, area: Rect): Tree {
  if ('id' in t) return t
  const first = has(t.a, id)
  if (!first && !has(t.b, id)) return t
  const [ra, rb] = halves(t, area)
  const inner = first ? moveEdge(t.a, id, side, px, ra) : moveEdge(t.b, id, side, px, rb)
  if (inner !== (first ? t.a : t.b)) return first ? { ...t, a: inner } : { ...t, b: inner }
  const wanted = t.dir === 'row' ? (first ? 'right' : 'left') : first ? 'down' : 'up'
  if (side !== wanted) return t
  const size = (t.dir === 'row' ? area.w : area.h) - GAP
  const min = Math.min(0.5, (t.dir === 'row' ? MIN_W : MIN_H) / size)
  return { ...t, ratio: clamp(t.ratio + px / size, min, 1 - min) }
}

/** Gives a window more or less of the split it is in. */
export function grow(t: Tree, id: number, by: number): Tree {
  if ('id' in t) return t
  if ('id' in t.a && t.a.id === id) return { ...t, ratio: clamp(t.ratio + by, 0.15, 0.85) }
  if ('id' in t.b && t.b.id === id) return { ...t, ratio: clamp(t.ratio - by, 0.15, 0.85) }
  return { ...t, a: grow(t.a, id, by), b: grow(t.b, id, by) }
}

/** Turns the split a window is in from side by side to stacked, or back. */
export function flip(t: Tree, id: number): Tree {
  if ('id' in t) return t
  if (('id' in t.a && t.a.id === id) || ('id' in t.b && t.b.id === id)) return { ...t, dir: t.dir === 'row' ? 'column' : 'row' }
  return { ...t, a: flip(t.a, id), b: flip(t.b, id) }
}

/** The closest window in a direction, preferring ones that line up. */
export function neighbour(rects: Map<number, Rect>, id: number, side: Side): number | undefined {
  const me = rects.get(id)
  if (!me) return
  const mid = (r: Rect) => [r.x + r.w / 2, r.y + r.h / 2] as const
  const [mx, my] = mid(me)
  let best: number | undefined, cost = Infinity
  for (const [k, r] of rects) {
    if (k === id) continue
    const [x, y] = mid(r)
    const ahead = { left: mx - x, right: x - mx, up: my - y, down: y - my }[side]
    if (ahead < 1) continue
    const sideways = side === 'left' || side === 'right' ? Math.abs(y - my) : Math.abs(x - mx)
    const overlaps = side === 'left' || side === 'right' ? r.y < me.y + me.h && me.y < r.y + r.h : r.x < me.x + me.w && me.x < r.x + r.w
    const c = ahead + sideways * 2 + (overlaps ? 0 : 1e5)
    if (c < cost) [best, cost] = [k, c]
  }
  return best
}
