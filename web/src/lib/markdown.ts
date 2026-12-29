// The Markdown that agents write, as data: ui/Markdown.svelte draws it without ever putting their text into HTML.
export type Inline = string | { kind: 'b' | 'i' | 's'; in: Inline[] } | { kind: 'code'; text: string } | { kind: 'a'; to: string; in: Inline[] } | { kind: 'file'; path: string; in: Inline[] }
export type Block =
  | { kind: 'p' | 'h'; in: Inline[] }
  | { kind: 'code'; text: string; language: string }
  | { kind: 'list'; ordered: boolean; start: number; items: Block[][] }
  | { kind: 'quote'; in: Block[] }
  | { kind: 'table'; head: Inline[][]; rows: Inline[][][] }
  | { kind: 'hr' }

const marks = /(`+)(.+?)\1(?!`)|\*\*(\S(?:.*?\S)?)\*\*|__(\S(?:.*?\S)?)__(?!\w)|~~(\S(?:.*?\S)?)~~|\*(\S(?:.*?\S)?)\*|(?<!\w)_(\S(?:.*?\S)?)_(?!\w)|!?\[([^\]]*)]\((?:<([^>\n]+)>|(\/[^)\n"]*?)|([^)\s>]+))(?:\s+"[^"]*")?\)|(https?:\/\/[^\s<>()`"']*[^\s<>()`"'.,:;!?*_])|\\([\\`*_{}[\]()#+\-.!|~>])/s

function decoded(path: string) {
  try {
    return decodeURIComponent(path)
  } catch {
    return path
  }
}
/** A link to a file or folder of the server. */
export const fileLink = (name: string, path: string) => `[${name.replace(/[[\]]/g, '')}](${path.replace(/[%\s()<>"]/g, (c) => (/[()]/.test(c) ? '%' + c.charCodeAt(0).toString(16) : encodeURIComponent(c)))})`

export function inline(text: string): Inline[] {
  const out: Inline[] = []
  while (text) {
    const m = marks.exec(text)
    if (!m) break
    if (m.index) out.push(text.slice(0, m.index))
    const [all, , code, b, b2, s, i, i2, label, to1, to2, to3, url, plain] = m, to = to1 ?? to2 ?? to3
    if (code !== undefined) out.push({ kind: 'code', text: /^ .*\S.* $/s.test(code) ? code.slice(1, -1) : code })
    else if (b ?? b2) out.push({ kind: 'b', in: inline((b ?? b2)!) })
    else if (s) out.push({ kind: 's', in: inline(s) })
    else if (i ?? i2) out.push({ kind: 'i', in: inline((i ?? i2)!) })
    // Links to files are only opened where there is something to open them with.
    else if (to) out.push(/^https?:\/\//i.test(to) ? { kind: 'a', to, in: [label || to] } : to[0] === '/' ? { kind: 'file', path: decoded(to), in: [label || to] } : { kind: 'code', text: label || to })
    else if (url) out.push({ kind: 'a', to: url, in: [url] })
    else out.push(plain!)
    text = text.slice(m.index + all.length)
  }
  if (text) out.push(text)
  return out
}

/** For descriptions from elsewhere: takes out pictures and HTML, but nothing in code. */
export function withoutHtml(text: string): string {
  return text.split(/(^[ \t]*```[\s\S]*?^[ \t]*```|`[^`\n]+`)/m).map((part, i) => {
    if (i % 2) return part
    return part.replace(/<!--[\s\S]*?-->/g, '').replace(/<a\s[^>]*href=["'](https?:[^"']+)["'][^>]*>([\s\S]*?)<\/a>/gi, (_, to, inside) => (inside.replace(/<[^>]*>/g, '').trim() ? `[${inside.replace(/<[^>]*>/g, '').trim()}](${to})` : ''))
      .replace(/<br\s*\/?>/gi, '\n').replace(/<h[1-6][^>]*>\s*/gi, '\n### ').replace(/<\/(h[1-6]|p|div|tr|li)>/gi, '\n\n').replace(/<\/?[a-z][^<>]*>/gi, '')
      .replace(/!\[[^\]]*\](\([^)]*\)|\[[^\]]*\])/g, '').replace(/\[\s*\]\([^)]*\)/g, '')
  }).join('')
}

const fence = /^\s*(`{3,}|~{3,})\s*([^`\s]*)[^`]*$/, item = /^(\s*)([-*+]|\d{1,9}[.)])(\s+)(.*)$/, rule = /^\s{0,3}([-*_])(\s*\1){2,}\s*$/, heading = /^\s{0,3}#{1,6}\s+(.*?)\s*#*\s*$/
const divider = /^\s*\|?\s*:?-+:?\s*(\|\s*:?-+:?\s*)*\|?\s*$/
const cells = (line: string) => line.trim().replace(/^\||(?<!\\)\|$/g, '').split(/(?<!\\)\|/).map((c) => inline(c.trim().replaceAll('\\|', '|')))
const blank = (line: string | undefined) => !line?.trim()
const indent = (line: string) => line.length - line.trimStart().length

export function markdown(text: string): Block[] {
  return blocks(text.replaceAll('\r', '').replaceAll('\t', '    ').split('\n'))
}
function blocks(lines: string[]): Block[] {
  const out: Block[] = []
  let words: string[] = []
  const flush = () => {
    if (words.length) out.push({ kind: 'p', in: inline(words.join('\n')) })
    words = []
  }
  for (let i = 0; i < lines.length; i++) {
    const line = lines[i]!
    let m: RegExpExecArray | null
    if (blank(line)) flush()
    else if ((m = fence.exec(line))) {
      flush()
      const by = indent(line), code: string[] = []
      while (++i < lines.length && !(lines[i]!.trim().startsWith(m[1]!) && !lines[i]!.trim().replaceAll(m[1]![0]!, ''))) code.push(lines[i]!.slice(Math.min(by, indent(lines[i]!))))
      out.push({ kind: 'code', text: code.join('\n'), language: m[2]! })
    } else if (rule.test(line)) flush(), out.push({ kind: 'hr' })
    else if ((m = heading.exec(line))) flush(), out.push({ kind: 'h', in: inline(m[1]!) })
    else if (line.trimStart().startsWith('>')) {
      flush()
      const inside: string[] = []
      for (; i < lines.length && !blank(lines[i]); i++) inside.push(lines[i]!.replace(/^\s*> ?/, ''))
      i--
      out.push({ kind: 'quote', in: blocks(inside) })
    } else if (line.includes('|') && divider.test(lines[i + 1] ?? '') && lines[i + 1]!.includes('-')) {
      flush()
      const head = cells(line), rows: Inline[][][] = []
      for (i += 2; i < lines.length && lines[i]!.includes('|'); i++) rows.push(cells(lines[i]!))
      i--
      out.push({ kind: 'table', head, rows })
    } else if ((m = item.exec(line)) && (!words.length || !/^\d/.test(m[2]!) || parseInt(m[2]!) === 1)) {
      flush()
      const by = m[1]!.length, ordered = /^\d/.test(m[2]!), items: string[][] = []
      for (; i < lines.length; i++) {
        const l = lines[i]!, next = item.exec(l)
        if (blank(l)) {
          const after = lines.slice(i + 1).find((x) => !blank(x))
          if (after === undefined || (indent(after) <= by && !(indent(after) === by && item.test(after)))) break
          items.at(-1)!.push('')
        } else if (next && next[1]!.length <= by + 1) {
          if (/^\d/.test(next[2]!) !== ordered || next[1]!.length < by || rule.test(l)) break
          items.push([next[4]!])
        } else if (indent(l) > by) {
          const deep = Math.min(indent(l), by + m[2]!.length + Math.min(4, m[3]!.length))
          items.at(-1)!.push(l.slice(deep))
        } else if (blank(lines[i - 1]) || fence.test(l) || heading.test(l) || rule.test(l)) break
        else items.at(-1)!.push(l) // a line that goes on without being indented
      }
      i--
      out.push({ kind: 'list', ordered, start: parseInt(m[2]!) || 1, items: items.map(blocks) })
    } else words.push(line.trim())
  }
  flush()
  return out
}
