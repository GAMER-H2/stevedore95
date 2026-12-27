// The languages of the desktop. Texts are written in British English in the code, as t`Copy`; that text is also the
// key in the files of src/lang. The language is loaded before the desktop starts, so changing it reloads the page.

export const languages: Record<string, { name: string; locale: string }> = {
  'en-GB': { name: 'English (UK)', locale: 'en-GB' },
  'en-US': { name: 'English (US)', locale: 'en-US' },
  de: { name: 'Deutsch', locale: 'de-DE' },
  es: { name: 'Español', locale: 'es-ES' },
  fr: { name: 'Français', locale: 'fr-FR' },
  ja: { name: '日本語', locale: 'ja-JP' },
  ko: { name: '한국어', locale: 'ko-KR' },
  zh: { name: '简体中文', locale: 'zh-CN' },
  wingdings: { name: 'Wingdings', locale: 'en-GB' },
}
export interface Texts { /** Texts of the desktop. */ ui: Record<string, string>; /** What the server says. */ server: Record<string, string> }

const KEY = 's95-language' // for the login screen, where the user isn't known yet
const files = import.meta.glob<Texts>('../lang/*.json', { import: 'default' })

/** The language that fits the browser best. */
export function guess(wanted: readonly string[]): string {
  for (const w of wanted) {
    if (languages[w]) return w
    const short = w.split('-')[0]!.toLowerCase()
    if (short === 'en') return /-(US|PH|PR)$/i.test(w) ? 'en-US' : 'en-GB'
    if (languages[short]) return short
  }
  return 'en-GB'
}
export const own = () => guess(navigator.languages ?? [navigator.language])

export let language = 'en-GB'
let texts: Texts = { ui: {}, server: {} }
let patterns: [RegExp, string][] = []

/** For dates and numbers. English follows the browser, as many countries share it. */
export let locale: string | undefined

export function use(id: string, loaded: Texts, browser: readonly string[] = []) {
  language = id
  texts = loaded
  locale = browser.find((l) => l.split('-')[0] === languages[id]!.locale.split('-')[0] && (!id.startsWith('en-') || l === id)) ?? languages[id]!.locale
  patterns = Object.entries(texts.server).filter(([k]) => k.includes('{0}'))
    .sort((a, b) => b[0].replace(/\{\d\}/g, '').length - a[0].replace(/\{\d\}/g, '').length)
    .map(([k, v]) => [new RegExp('^' + k.replace(/[.*+?^$()|[\]\\]/g, '\\$&').replace(/\{\d\}/g, '([\\s\\S]*?)') + '$', 'i'), v])
}

/** Runs before anything else of the desktop. */
export async function start() {
  const saved = localStorage.getItem(KEY) ?? ''
  const id = languages[saved] ? saved : own()
  use(id, (await files[`../lang/${id}.json`]?.().catch(() => undefined)) ?? { ui: {}, server: {} }, navigator.languages)
  document.documentElement.lang = languages[id]!.locale
}
/** Remembers the user's language ('' follows the browser). True if the page has to be loaded again for it. */
export function choose(id: string): boolean {
  if (id) localStorage.setItem(KEY, id)
  else localStorage.removeItem(KEY)
  return (languages[id] ? id : own()) !== language
}

const fill = (text: string, values: unknown[]) => text.replace(/\{(\d)\}/g, (_, i) => String(values[i] ?? ''))

/** A text in the user's language. One that means two things starts with where it is: t`#taskbar Start`. Values may move: t`${free} free of ${total}` has the key "{0} free of {1}". */
export function t(text: TemplateStringsArray, ...values: unknown[]): string {
  const key = text.reduce((a, s, i) => a + `{${i - 1}}` + s)
  return fill(texts.ui[key] ?? key.replace(/^#\w+ /, ''), values)
}

/** A text from the server, such as an error. Parts of it can be such a text again. */
export function tr(text: string): string {
  const exact = texts.server[text] ?? texts.server[text.charAt(0).toLowerCase() + text.slice(1)] ?? texts.ui[text]
  if (exact !== undefined) return exact
  for (const [match, to] of patterns) {
    const found = match.exec(text)
    if (found) return fill(to, found.slice(1).map((s) => (s.includes(' ') && s !== text ? tr(s) : s)))
  }
  return text
}

/** Names in one text: "a, b and c". */
export const every = (names: string[]) => new Intl.ListFormat(locale, { type: 'conjunction' }).format(names)
