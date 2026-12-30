import { describe, expect, it } from 'vitest'
import { endingOf, iconOf, unknown, usual } from './kinds'
import type { FileEntry } from './types'

const entry = (name: string, more: Partial<FileEntry> = {}) => ({ name, dir: false, size: 1, ...more }) as FileEntry

describe('what opens a file', () => {
  it.each([['a.TXT', 'txt'], ['a.tar.gz', 'gz'], ['LICENSE', ''], ['.profile', ''], ['.config.json', 'json'], ['a.', ''], ['a b.c d', 'c d']])('ending of %s', (name, ending) => expect(endingOf(name)).toBe(ending))
  it.each([['a.png', 'preview'], ['a.PDF', 'preview'], ['a.ts', 'notepad'], ['a.tar.zst', 'extract'], ['a.xyz', ''], ['zip', '']])('usual program of %s', (name, id) => expect(usual(name)).toBe(id))
  it('knows what is unknown', () => {
    expect([entry('a.xyz'), entry('LICENSE'), entry('LICENSE', { text: true }), entry('a.xyz', { text: true }), entry('a.txt'), entry('a.xyz', { dir: true }), entry('a.xyz', { gone: true }), entry('x', { link: '/x/a.txt' })].map(unknown))
      .toEqual([true, true, false, true, false, false, false, false])
    expect([entry('a.xyz'), entry('LICENSE'), entry('LICENSE', { text: true })].map(iconOf)).toEqual(['unknown', 'unknown', 'notepad'])
  })
  it('looks at what a shortcut leads to', () => {
    expect(iconOf(entry('Pictures', { via: 'folder', link: '/x' }))).toBe('folder')
    expect(iconOf(entry('Holiday', { via: 'file', link: '/x/a.png' }))).toBe('picture')
    expect(iconOf(entry('Shortcut to a', { link: '/x/a.zip' }))).toBe('archive')
    expect(iconOf(entry('a.txt へのショートカット', { link: '/x/a.txt' }))).toBe('notepad')
    expect(iconOf(entry('film.mp4', { link: '/x/8f3a' }))).toBe('film')
    expect(iconOf(entry('Site', { via: 'web', link: 'https://example.com' }))).toBe('ie')
  })
})
