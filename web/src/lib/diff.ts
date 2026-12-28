export interface FileDiff { name: string; kind: 'new' | 'deleted' | 'renamed' | 'changed'; plus: number; minus: number; lines: string[] }
/** Cuts what "git diff" says into files. */
export function diffs(text: string): FileDiff[] {
  const out: FileDiff[] = []
  let f: FileDiff | undefined, body = false
  for (const line of text.split('\n')) {
    if (line.startsWith('diff --git ')) {
      // Names with odd characters are in quotes, and one that didn't change is there twice.
      const names = line.slice(11), half = names.slice(2, (names.length - 1) / 2)
      out.push((f = { name: names === `a/${half} b/${half}` ? half : names.replace(/^.* "?b\//, '').replace(/"$/, ''), kind: 'changed', plus: 0, minus: 0, lines: [] }))
      body = false
    } else if (!f) continue
    else if (!body && !line.startsWith('@@')) {
      if (line.startsWith('new file')) f.kind = 'new'
      else if (line.startsWith('deleted file')) f.kind = 'deleted'
      else if (line.startsWith('rename to ')) [f.kind, f.name] = ['renamed', line.slice(10)]
      else if (line.startsWith('Binary files')) f.lines.push(line)
    } else {
      body = true
      if (line.startsWith('+')) f.plus++
      else if (line.startsWith('-')) f.minus++
      f.lines.push(line)
    }
  }
  for (const x of out) while (x.lines.at(-1) === '') x.lines.pop()
  return out
}
