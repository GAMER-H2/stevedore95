// Finds every text in the source, for the test that checks the translations. Not part of the desktop.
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
