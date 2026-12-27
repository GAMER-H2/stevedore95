import { expect, test } from 'vitest'
import { around, chord, dig, flag, left, levels, newGame, type Game } from './mines'

/** A board from a drawing: * is a mine. */
function board(...rows: string[]): Game {
  const g = newGame({ w: rows[0]!.length, h: rows.length, mines: 0 })
  g.state = 'playing'
  rows.join('').split('').forEach((c, i) => (g.cells[i]!.mine = c === '*'))
  g.mines = g.cells.filter((c) => c.mine).length
  g.cells.forEach((c, i) => (c.near = around(g, i).filter((k) => g.cells[k]!.mine).length))
  return g
}

test('the first click always opens an area, with the right number of mines', () => {
  for (const l of Object.values(levels)) for (let n = 0; n < 60; n++) {
    const g = newGame(l), i = Math.floor(Math.random() * g.cells.length)
    dig(g, i)
    expect(g.state).not.toBe('lost')
    expect(g.cells.filter((c) => c.mine).length).toBe(l.mines)
    expect(g.cells[i]!.near).toBe(0)
    expect(around(g, i).every((k) => g.cells[k]!.open)).toBe(true)
  }
})

test('opening spreads up to the numbers, and flags stop it', () => {
  const g = board('...*', '....', '....')
  flag(g, 8)
  dig(g, 0)
  expect(g.cells.map((c) => (c.open ? c.near : c.flag ? 'F' : '-')).join('')).toBe('001-0011F000')
  expect(g.state).toBe('playing')
  flag(g, 8)
  dig(g, 8)
  expect(g.state).toBe('won')
  expect(left(g)).toBe(0)
})

test('hitting a mine', () => {
  const g = board('.*', '..')
  flag(g, 1)
  dig(g, 1)
  expect(g.state).toBe('playing')
  flag(g, 1)
  dig(g, 1)
  expect([g.state, g.hit]).toEqual(['lost', 1])
  dig(g, 0)
  expect(g.cells[0]!.open).toBe(false)
})

test('chords need every flag, and punish a wrong one', () => {
  let g = board('*..', '...', '..*')
  dig(g, 4)
  chord(g, 4)
  expect(g.cells.filter((c) => c.open).length).toBe(1)
  flag(g, 0)
  flag(g, 8)
  chord(g, 4)
  expect(g.state).toBe('won')
  g = board('*..', '...', '..*')
  dig(g, 4)
  flag(g, 1)
  flag(g, 8)
  chord(g, 4)
  expect(g.state).toBe('lost')
})
