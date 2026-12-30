// Keys that the keyboard of a phone doesn't have, for ui/Keys.svelte: they are pressed as if they came from a real one.

export interface Mods { ctrlKey: boolean; altKey: boolean; shiftKey: boolean; metaKey: boolean }
export interface Press { key: string; code: string; keyCode: number; shiftKey?: boolean }

/** Whether a key belongs to an input method, such as Enter that accepts a Japanese word. Safari only tells by the 229. */
export const composing = (e: KeyboardEvent) => e.isComposing || e.keyCode === 229

const special: Record<string, number> = {
  Escape: 27, Tab: 9, Enter: 13, Backspace: 8, Insert: 45, Delete: 46, Home: 36, End: 35, PageUp: 33, PageDown: 34, ArrowLeft: 37, ArrowUp: 38, ArrowRight: 39, ArrowDown: 40,
}
/** By name, such as "Escape" or "F5". */
export const named = (key: string): Press => ({ key, code: key, keyCode: special[key] ?? 111 + Number(key.slice(1)) })

const signs: [code: string, keyCode: number, both: string][] = [
  ['Backquote', 192, '`~'], ['Minus', 189, '-_'], ['Equal', 187, '=+'], ['BracketLeft', 219, '[{'], ['BracketRight', 221, ']}'], ['Backslash', 220, '\\|'], ['Semicolon', 186, ';:'], ['Quote', 222, '\'"'],
  ['Comma', 188, ',<'], ['Period', 190, '.>'], ['Slash', 191, '/?'], ...[...')!@#$%^&*('].map((c, i): [string, number, string] => [`Digit${i}`, 48 + i, i + c]),
]
/** The key of an American keyboard for a character, or undefined for others. */
export function keyFor(c: string): Press | undefined {
  const other = ({ '\r': 'Enter', '\n': 'Enter', '\t': 'Tab', '\x7f': 'Backspace', '\b': 'Backspace' } as Record<string, string>)[c]
  if (other) return named(other)
  if (c === ' ') return { key: c, code: 'Space', keyCode: 32 }
  if (/^[a-z]$/i.test(c)) return { key: c, code: 'Key' + c.toUpperCase(), keyCode: c.toUpperCase().charCodeAt(0), shiftKey: c !== c.toLowerCase() }
  const sign = c && signs.find(([, , both]) => both.includes(c))
  return sign ? { key: c, code: sign[0], keyCode: sign[1], shiftKey: sign[2][1] === c } : undefined
}

/** What terminals send for a key with Super, for keys that have a code for it. '' for others. */
export function withSuper(e: Mods & { key: string }): string {
  const mod = 9 + (e.shiftKey ? 1 : 0) + (e.altKey ? 2 : 0) + (e.ctrlKey ? 4 : 0)
  const letter = ({ ArrowUp: 'A', ArrowDown: 'B', ArrowRight: 'C', ArrowLeft: 'D', End: 'F', Home: 'H', F1: 'P', F2: 'Q', F3: 'R', F4: 'S' } as Record<string, string>)[e.key]
  const n = ({ Insert: 2, Delete: 3, PageUp: 5, PageDown: 6, F5: 15, F6: 17, F7: 18, F8: 19, F9: 20, F10: 21, F11: 23, F12: 24 } as Record<string, number>)[e.key]
  return letter ? `\x1b[1;${mod}${letter}` : n ? `\x1b[${n};${mod}~` : ''
}

const held = [['ctrlKey', 'Control', 17], ['altKey', 'Alt', 18], ['shiftKey', 'Shift', 16], ['metaKey', 'Meta', 91]] as const

/** Presses a key and lets it go, with the others around it. */
export function press(on: HTMLElement, p: Press, mods: Mods) {
  const now: Mods = { ctrlKey: false, altKey: false, shiftKey: false, metaKey: false }
  const send = (type: string, key: string, code: string, keyCode: number) => {
    const e = new KeyboardEvent(type, { key, code, ...now, bubbles: true, cancelable: true })
    // Older, but what terminals look at.
    for (const n of ['keyCode', 'which']) Object.defineProperty(e, n, { value: keyCode })
    on.dispatchEvent(e)
  }
  const want = { ...mods, shiftKey: mods.shiftKey || !!p.shiftKey }, down = held.filter(([m]) => want[m])
  for (const [m, key, n] of down) (now[m] = true), send('keydown', key, key + 'Left', n)
  const key = want.shiftKey && p.key.length === 1 ? p.key.toUpperCase() : p.key
  send('keydown', key, p.code, p.keyCode)
  send('keyup', key, p.code, p.keyCode)
  for (const [m, key, n] of down.toReversed()) (now[m] = false), send('keyup', key, key + 'Left', n)
}
