import { describe, expect, it } from 'vitest'
import { calculate, rank, type Item } from './search'

const items: Item[] = [
  { id: 'computer', label: 'My Computer', words: 'disks drives' },
  { id: 'tasks', label: 'Task Manager', words: 'processes' },
  { id: 'terminal', label: 'Terminal', words: 'shell bash' },
  { id: 'mines', label: 'Minesweeper', words: 'game' },
  { id: 'jelly', label: 'Jellyfin' },
  { id: 'restart', label: 'Restart Jellyfin', verb: true },
]
const find = (q: string, used = {}) => rank(q, items, used).map((i) => i.id)

describe('rank', () => {
  it('finds by start, initials, any word, other words and part of a word', () => {
    expect(find('ter')).toEqual(['terminal'])
    expect(find('tm')).toEqual(['tasks'])
    expect(find('comp')).toEqual(['computer'])
    expect(find('bash')).toEqual(['terminal'])
    expect(find('sweep')).toEqual(['mines'])
    expect(find('man ta')).toEqual(['tasks'])
    expect(find('mycomputer')).toEqual(['computer'])
  })
  it('needs the verb for an action', () => {
    expect(find('jelly')).toEqual(['jelly'])
    expect(find('res jel')).toEqual(['restart'])
  })
  it('lifts what is used often, but not over a much better match', () => {
    expect(find('t')).toEqual(['tasks', 'terminal'])
    expect(find('t', { terminal: 3 })).toEqual(['terminal', 'tasks'])
    expect(find('terminal', { tasks: 99 })[0]).toBe('terminal')
  })
  it('finds nothing for nothing', () => {
    for (const q of ['', '  ', '?', 'zzz']) expect(find(q)).toEqual([])
  })
})

describe('calculate', () => {
  it('works out sums', () => {
    for (const [q, a] of [['2+2', '4'], ['2 * (3 + 4)', '14'], ['0.1+0.2', '0.3'], ['-2^2', '-4'], ['2^3^2', '512'], ['10-4-3', '3'], ['20% * 50', '10'], ['7/2', '3.5'], ['3 × 4', '12'], ['= 1 - -1', '2']])
      expect(calculate(q!), q).toBe(a)
  })
  it('leaves other text alone', () => {
    for (const q of ['2', '-5', 'a+b', '2+', '(2', '1/0', '2 3+1', 'word95 - x', '1..2+1', '']) expect(calculate(q), q).toBeNull()
  })
})
