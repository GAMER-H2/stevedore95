// The rules of Minesweeper.
import { t } from './i18n'
export const levels = { beginner: { name: t`Beginner`, w: 9, h: 9, mines: 10 }, intermediate: { name: t`Intermediate`, w: 16, h: 16, mines: 40 }, expert: { name: t`Expert`, w: 30, h: 16, mines: 99 } }
export type Level = keyof typeof levels
export interface Cell { mine: boolean; open: boolean; flag: boolean; near: number }
export interface Game { w: number; h: number; mines: number; state: 'new' | 'playing' | 'won' | 'lost'; cells: Cell[]; /** the mine that ended the game */ hit: number }

export const newGame = ({ w, h, mines }: { w: number; h: number; mines: number }): Game =>
  ({ w, h, mines, state: 'new', hit: -1, cells: Array.from({ length: w * h }, () => ({ mine: false, open: false, flag: false, near: 0 })) })

export function around(g: Game, i: number): number[] {
  const x = i % g.w, y = Math.floor(i / g.w), out: number[] = []
  for (let b = Math.max(0, y - 1); b <= Math.min(g.h - 1, y + 1); b++)
    for (let a = Math.max(0, x - 1); a <= Math.min(g.w - 1, x + 1); a++) if (a !== x || b !== y) out.push(b * g.w + a)
  return out
}

/** Mines are placed at the first click, never on or next to it. */
function place(g: Game, first: number, random: () => number) {
  const keep = new Set([first, ...around(g, first)])
  const spots = g.cells.map((_, i) => i).filter((i) => !keep.has(i))
  for (let n = 0; n < g.mines; n++) {
    const j = n + Math.floor(random() * (spots.length - n))
    ;[spots[n], spots[j]] = [spots[j]!, spots[n]!]
    g.cells[spots[n]!]!.mine = true
  }
  g.cells.forEach((c, i) => (c.near = around(g, i).filter((k) => g.cells[k]!.mine).length))
}

export const over = (g: Game) => g.state === 'won' || g.state === 'lost'
export const left = (g: Game) => g.mines - g.cells.filter((c) => c.flag).length

export function dig(g: Game, i: number, random = Math.random) {
  if (over(g) || g.cells[i]!.flag || g.cells[i]!.open) return
  if (g.state === 'new') {
    place(g, i, random)
    g.state = 'playing'
  }
  if (g.cells[i]!.mine) {
    g.state = 'lost'
    g.hit = i
    return
  }
  const todo = [i]
  while (todo.length) {
    const k = todo.pop()!, c = g.cells[k]!
    if (c.open || c.flag) continue
    c.open = true
    if (!c.near) todo.push(...around(g, k))
  }
  if (g.cells.every((c) => c.open || c.mine)) {
    g.state = 'won'
    for (const c of g.cells) c.flag = c.mine
  }
}

export function flag(g: Game, i: number) {
  if (!over(g) && !g.cells[i]!.open) g.cells[i]!.flag = !g.cells[i]!.flag
}

/** Clicking a number whose mines are all flagged opens everything else around it. */
export function chord(g: Game, i: number) {
  const c = g.cells[i]!, near = around(g, i)
  if (over(g) || !c.open || !c.near || near.filter((k) => g.cells[k]!.flag).length !== c.near) return
  for (const k of near) dig(g, k)
}
