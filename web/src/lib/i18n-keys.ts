// Finds every text in the source, for the translations (scripts/lang.ts and the tests). Not part of the desktop.
import { readFileSync, readdirSync } from 'node:fs'
import ts from 'typescript'

/** The tagged templates of a file: t`...`, whatever t was imported as. */
export function keysOf(code: string): string[] {
  const tag = /import \{[^}]*\bt(?: as (\w+))?\b[^}]*\} from '[./]*(?:lib\/)?i18n'/.exec(code)
  if (!tag) return []
  const name = tag[1] ?? 't'
  const out: string[] = []
  const scan = (text: string) => {
    for (const m of text.matchAll(new RegExp(`(?<![\\w.])${name}\``, 'g'))) {
      const file = ts.createSourceFile('x.ts', text.slice(m.index), ts.ScriptTarget.Latest)
      const first = file.statements[0]
      const e = first && ts.isExpressionStatement(first) ? first.expression : undefined
      let n: ts.Node | undefined = e
      while (n && !ts.isTaggedTemplateExpression(n)) n = ts.isBinaryExpression(n) ? n.left : ts.isConditionalExpression(n) ? n.condition : ts.isPropertyAccessExpression(n) || ts.isElementAccessExpression(n) || ts.isCallExpression(n) || ts.isAsExpression(n) ? n.expression : undefined
      if (!n) throw new Error('unreadable text: ' + text.slice(m.index, m.index + 80))
      const tpl = (n as ts.TaggedTemplateExpression).template
      out.push(ts.isNoSubstitutionTemplateLiteral(tpl) ? tpl.text : tpl.head.text + tpl.templateSpans.map((s, i) => `{${i}}` + s.literal.text).join(''))
    }
  }
  scan(code)
  return out
}

export function allKeys(dir: string): string[] {
  const keys = new Set<string>()
  for (const f of readdirSync(dir, { recursive: true, encoding: 'utf8' }))
    if (/\.(svelte|ts)$/.test(f) && !/test|i18n/.test(f)) for (const k of keysOf(readFileSync(dir + '/' + f, 'utf8'))) keys.add(k)
  return [...keys]
}

/** Names and measures that are the same everywhere. */
export const same = new Set(['compose.yaml', '.env', 'RAID', 'CPU', 'RAM', 'PID', 'Mac', 'Windows', 'Linux', '{0} - Stevedore95', '404 Not Found', 'docker compose', 'Docker', 'DVD Logo', 'Stevedore95 {0}', 'GB', '{0}m', '{0}h {1}m'])

const values = (s: string) => [...new Set(s.match(/\{\d\}/g))].sort().join()
/** What is wrong with a translation, if anything. */
export function problem(key: string, text: string): string | undefined {
  if (values(key) !== values(text)) return `has the values ${values(text) || '(none)'} instead of ${values(key) || '(none)'}`
  if (/^\n*/.exec(key)![0] !== /^\n*/.exec(text)![0]) return 'starts with other line breaks'
}
/** Finds what the server says with values in it, such as "there is no folder {0}". Also used by the desktop. */
export { matcher } from './i18n-match.ts'

/** Words that Americans spell or say otherwise. */
export const isBritish = (s: string) => /colou?r|centre|favourite|\b\w{3,}(is(e|es|ed|ing|ation))\b|behaviour|catalogue|grey|\bfilms?\b|TV series|licen[cs]e|cancell|labell/i.test(s) && !/\b(otherwise|precise|noise|raise[sd]?|advis\w+|exercise|enterprise|promise|rise[sn]?|wise|premise|likewise|surprise|this|exis\w*|advertis\w*|revis\w*|supervis\w*|disguise|compris\w*)\b/i.test(s)
