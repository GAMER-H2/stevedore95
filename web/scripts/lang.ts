// Keeps the files of src/lang complete: npm run lang
//
// Texts that are gone are taken out. New ones are written to lang-todo.json, with a place for each language: fill
// that in and run this again, and they are moved to where they belong. "npm run lang -- --check" changes nothing
// and fails if there is anything to do.
import { execFileSync } from 'node:child_process'
import { existsSync, readdirSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { allKeys, isBritish, matcher, problem, same } from '../src/lib/i18n-keys.ts'

type Texts = { ui: Record<string, string>; server: Record<string, string> }
const TODO = 'lang-todo.json'
const check = process.argv.includes('--check')
const ids = readdirSync('src/lang').map((f) => f.replace('.json', ''))
const langs = Object.fromEntries(ids.map((id) => [id, JSON.parse(readFileSync(`src/lang/${id}.json`, 'utf8')) as Texts]))
const todo: Record<string, Record<string, string>> = existsSync(TODO) ? JSON.parse(readFileSync(TODO, 'utf8')) : {}

const ui = allKeys('src').filter((k) => !same.has(k))
const spoken = JSON.parse(execFileSync('go', ['run', './dev/texts'], { cwd: '..', encoding: 'utf8', maxBuffer: 1 << 26 })) as string[]
// The desktop looks up what the server says in the texts of the desktop too, whatever its first letter.
const low = (s: string) => s.charAt(0).toLowerCase() + s.slice(1)
const inUi = new Set(ui)
const server = spoken.filter((k) => !inUi.has(k))
/** Which texts of a file are still needed: those the server says, and patterns that fit one of them. */
const keep = (texts: Texts) => {
  const all = new Set(server.map(low))
  return Object.keys(texts.server).filter((k) => all.has(low(k)) || (k.includes('{0}') && server.some((s) => matcher(k).test(s))))
}
const known = (texts: Texts, k: string) => {
  const list = Object.keys(texts.server)
  return list.some((x) => low(x) === low(k)) || list.some((x) => x.includes('{0}') && x.replace(/\{\d\}/g, '').trim().length > 8 && matcher(x).test(k))
}

let gone = 0, bad = 0
const missing: typeof todo = {}
for (const id of ids) {
  const old = langs[id]!
  const add = (part: 'ui' | 'server', k: string) => {
    const text = todo[k]?.[id]
    const wrong = text && problem(k, text)
    if (wrong) console.log(`${id}: ${JSON.stringify(k)}: ${wrong}`), bad++
    if (text && !wrong) old[part][k] = text
    // American English only lists what differs.
    else if (id !== 'en-US' || (isBritish(k) && text === undefined)) (missing[k] ??= {})[id] = text ?? ''
  }
  for (const k of ui) if (!old.ui[k]) add('ui', k)
  for (const k of server) if (!known(old, k)) add('server', k)
  const need = { ui: new Set(ui), server: new Set(keep(old)) }
  for (const part of ['ui', 'server'] as const) for (const k of Object.keys(old[part])) if (!need[part].has(k)) {
    if (check) console.log(`${id}: no longer used: ${JSON.stringify(k)}`)
    delete old[part][k]
    gone++
  }
}
const open = Object.keys(missing)
if (check) {
  for (const k of open) console.log(`missing in ${Object.keys(missing[k]!).join(', ')}: ${JSON.stringify(k)}`)
  if (open.length || gone || bad) {
    console.log('\nRun "npm run lang" in web, and fill in lang-todo.json.')
    process.exit(1)
  }
  console.log(`${ids.length} languages are complete: ${ui.length} texts of the desktop, ${server.length} of the server.`)
} else {
  for (const id of ids) writeFileSync(`src/lang/${id}.json`, JSON.stringify(langs[id], null, 1) + '\n')
  if (open.length) writeFileSync(TODO, JSON.stringify(missing, null, 1) + '\n')
  else rmSync(TODO, { force: true })
  console.log(`${gone} taken out. ${open.length ? `${open.length} to translate in web/${TODO}; then run this again.` : 'Every language is complete.'}`)
  if (bad) process.exit(1)
}
