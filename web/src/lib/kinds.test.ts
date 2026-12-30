import { describe, expect, it } from 'vitest'
import { endingOf, iconOf, usual } from './kinds'
import type { FileEntry } from './types'

const entry = (name: string, more: Partial<FileEntry> = {}) => ({ name, dir: false, size: 1, ...more }) as FileEntry

describe('what opens a file', () => {
  it.each([['a.TXT', 'txt'], ['a.tar.gz', 'gz'], ['LICENSE', ''], ['.profile', ''], ['.config.json', 'json'], ['a.', ''], ['a b.c d', 'c d']])('ending of %s', (name, ending) => expect(endingOf(name)).toBe(ending))
  it.each([['a.png', 'preview'], ['a.PDF', 'preview'], ['a.ts', 'notepad'], ['a.tar.zst', 'extract'], ['a.xyz', ''], ['zip', '']])('usual program of %s', (name, id) => expect(usual(name)).toBe(id))
  it('looks at what a shortcut leads to', () => {
    expect(iconOf(entry('Pictures', { via: 'folder', link: '/x' }))).toBe('folder')
    expect(iconOf(entry('Holiday', { via: 'file', link: '/x/a.png' }))).toBe('picture')
    expect(iconOf(entry('Shortcut to a', { link: '/x/a.zip' }))).toBe('archive')
    expect(iconOf(entry('a.txt へのショートカット', { link: '/x/a.txt' }))).toBe('notepad')
    expect(iconOf(entry('film.mp4', { link: '/x/8f3a' }))).toBe('film')
    expect(iconOf(entry('Site', { via: 'web', link: 'https://example.com' }))).toBe('ie')
  })
})
