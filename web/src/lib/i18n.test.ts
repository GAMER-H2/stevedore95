import { readFileSync, readdirSync } from 'node:fs'
import { afterEach, describe, expect, it } from 'vitest'
import { guess, languages, t, tr, use, type Texts } from './i18n'
import { allKeys } from './i18n-keys'

const load = (id: string): Texts => JSON.parse(readFileSync(`src/lang/${id}.json`, 'utf8'))
const files = readdirSync('src/lang').map((f) => f.replace('.json', ''))
const full = files.filter((id) => id !== 'en-US')
const keys = allKeys('src')
// Names and measures that are the same everywhere.
const same = new Set(['compose.yaml', '.env', 'RAID', 'CPU', 'RAM', 'PID', 'Mac', 'Windows', 'Linux', '{0} - Stevedore95', '404 Not Found', 'docker compose', 'Docker', 'DVD Logo', 'Stevedore95 {0}', 'GB', '{0}m', '{0}h {1}m'])
const holes = (s: string) => [...new Set(s.match(/\{\d\}/g))].sort().join()

afterEach(() => use('en-GB', { ui: {}, server: {} }))

describe('translations', () => {
  it('has a file for every language', () => expect([...files, 'en-GB', 'wingdings'].sort()).toEqual(Object.keys(languages).sort()))
  it.each(full)('%s has every text of the desktop', (id) => {
    const ui = load(id).ui
    expect(keys.filter((k) => !same.has(k) && !ui[k])).toEqual([])
  })
  it.each(files)('%s has no texts that are gone', (id) => expect(Object.keys(load(id).ui).filter((k) => !keys.includes(k))).toEqual([]))
  it('knows the same server texts in every language', () => {
    for (const id of full) expect(Object.keys(load(id).server)).toEqual(Object.keys(load('de').server))
  })
  it.each(files)('%s keeps the values and the outer spaces', (id) => {
    const { ui, server } = load(id)
    for (const [k, v] of Object.entries({ ...ui, ...server })) {
      expect(holes(v), k).toBe(holes(k))
      expect(/^\n*/.exec(v)![0], k).toBe(/^\n*/.exec(k)![0])
    }
  })
})

describe('texts', () => {
  it('may move the values', () => {
    use('ja', load('ja'))
    expect(t`{0} free of {1}`).toBeTruthy()
    use('de', { ui: { '{0} free of {1}': 'von {1} sind {0} frei' }, server: {} })
    expect(t`${'2 GB'} free of ${'5 GB'}`).toBe('von 5 GB sind 2 GB frei')
    expect(t`Unknown`).toBe('Unknown')
    expect(t`#place Unknown`).toBe('Unknown')
  })
  it('translates what the server says, also inside of it', () => {
    use('de', load('de'))
    const de = load('de').server
    expect(tr('Wrong password')).toBe(de['wrong password'])
    expect(tr("Could not start: the disk isn't connected")).toBe(de['could not start: {0}']!.replace('{0}', de["the disk isn't connected"]!))
    expect(tr('something new')).toBe('something new')
  })
  it('follows the browser', () => {
    expect(guess(['ja-JP', 'en'])).toBe('ja')
    expect(guess(['en-US'])).toBe('en-US')
    expect(guess(['en-AU'])).toBe('en-GB')
    expect(guess(['zh-TW'])).toBe('zh')
    expect(guess(['fi', 'de-AT'])).toBe('de')
    expect(guess(['fi'])).toBe('en-GB')
  })
})
