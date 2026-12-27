// The part of Start search that doesn't need a browser: matching, ranking and sums.

export interface Item {
  id: string
  label: string
  /** Other words people may type for it. */
  words?: string
  /** An action such as "Restart Jellyfin" only shows up when its verb is typed. */
  verb?: boolean
}

const split = (s: string) => s.toLowerCase().split(/[^\p{L}\p{N}]+/u).filter(Boolean)

/** How well an item fits, from 0 (not at all) to 100. */
export function score(query: string, item: Item): number {
  const q = query.trim().toLowerCase()
  const typed = split(q)
  const label = item.label.toLowerCase()
  const parts = split(label)
  const extra = split(item.words ?? '')
  if (!typed.length || (item.verb && ![parts[0], extra[0]].some((p) => p?.startsWith(typed[0]!)))) return 0
  const tight = typed.join('')
  if (label === q || parts.join('') === tight) return 100
  if (label.startsWith(q) || parts.join('').startsWith(tight)) return 90
  if (parts.some((p) => p.startsWith(tight))) return 75
  if (tight.length > 1 && parts.map((p) => p[0]).join('').startsWith(tight)) return 70
  if (typed.every((t) => parts.some((p) => p.startsWith(t)))) return 65
  if (typed.every((t) => [...parts, ...extra].some((p) => p.startsWith(t)))) return 50
  // Chinese and Japanese have no spaces between words.
  if ((tight.length > 3 || /[\u3000-\uffef]/.test(q)) && label.includes(q)) return 40
  return 0
}

/** The best matches first. Things that are opened often move up among similar matches. */
export function rank<T extends Item>(query: string, items: T[], used: Record<string, number>, max = 12): T[] {
  return items
    .map((item, i) => ({ item, i, s: score(query, item) }))
    .filter((x) => x.s)
    .map((x) => ({ ...x, s: x.s + Math.min(12, (used[x.item.id] ?? 0) * 2) }))
    .sort((a, b) => b.s - a.s || a.i - b.i)
    .slice(0, max)
    .map((x) => x.item)
}

/** The answer to a sum such as "2 * (3 + 4)", or null if it isn't one. */
export function calculate(text: string): string | null {
  const s = text.replace(/^\s*=/, '').replace(/\s+/g, ' ').replace(/×/g, '*').replace(/÷/g, '/').replace(/−/g, '-').trim()
  if (s.length > 200 || !/\d/.test(s) || !/[-+*/^%(]/.test(s.slice(1))) return null
  const tokens = s.match(/\d+(?:\.\d*)?|\.\d+|[-+*/^%()]|\S/g) ?? []
  let i = 0
  const fail = (): never => {
    throw new Error()
  }
  const sum = (): number => {
    let v = product()
    while (tokens[i] === '+' || tokens[i] === '-') v = tokens[i++] === '+' ? v + product() : v - product()
    return v
  }
  const product = (): number => {
    let v = signed()
    while (tokens[i] === '*' || tokens[i] === '/') v = tokens[i++] === '*' ? v * signed() : v / signed()
    return v
  }
  const signed = (): number => {
    if (tokens[i] === '-') return i++, -signed()
    const v = value()
    return tokens[i] === '^' ? (i++, v ** signed()) : v
  }
  const value = (): number => {
    const t = tokens[i++] ?? fail()
    let v: number
    if (t === '(') {
      v = sum()
      if (tokens[i++] !== ')') fail()
    } else v = /^[\d.]/.test(t) ? Number(t) : fail()
    while (tokens[i] === '%') i++, (v /= 100)
    return v
  }
  try {
    const v = sum()
    return i === tokens.length && Number.isFinite(v) ? String(Number(v.toPrecision(12))) : null
  } catch {
    return null
  }
}
