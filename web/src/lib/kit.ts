// The look of the desktop for the pages of programs, which run in a frame. Their authors write plain pixels, so the
// whole page is zoomed there instead of using --k; what comes from the desktop is adjusted, so that it stays sharp.

const PART = /url\("[^"]*"\)|round\((?:calc\()?(-?[\d.]+)px \* var\(--k\)\)?, 1px\)|(?<![\w.#-])(-?[12])px\b/g
export const forFrame = (css: string) =>
  css.replace(PART, (all, length?: string, line?: string) => (length ? `calc(round(${length}px * var(--zoom), 1px) / var(--zoom))` : line ? `calc(${line}px / var(--zoom))` : all))

const SKIP = /^(#app|html, body, #app|\[data-|\*$|::-webkit-scrollbar|\.sb|\.(tall|wide|off)\b|\.pattern|body$)/
/** Set by the page itself. */
const OWN = `
html { zoom: var(--zoom); height: calc(100vh / var(--zoom)); }
body { margin: 0; background: var(--face); -webkit-font-smoothing: var(--smooth); text-rendering: geometricPrecision; user-select: none; -webkit-user-select: none; }
* { box-sizing: border-box; }
@supports (-moz-appearance: none) { * { scrollbar-color: var(--face) var(--light); } }
::-webkit-scrollbar { width: 16px; height: 16px; background: repeating-conic-gradient(var(--hi) 0 25%, var(--face) 0 50%) 0 0 / 2px 2px; }
::-webkit-scrollbar-thumb, ::-webkit-scrollbar-button { background: var(--face); box-shadow: var(--window); }
::-webkit-scrollbar-corner { background: var(--face); }
`
let sheet = ''
/** The desktop's own styles (win95.css and its fonts), without what belongs to its windows. */
function styles() {
  if (sheet) return sheet
  const own = [...document.styleSheets].find((s) => [...s.cssRules].some((r) => r instanceof CSSLayerBlockRule && [...r.cssRules].some((x) => x.cssText.startsWith(':root') && x.cssText.includes('--raised'))))
  if (!own) return ''
  const take = (rules: CSSRuleList) => {
    for (const r of rules) {
      // The fonts are loaded from the desktop's address.
      if (r instanceof CSSFontFaceRule) sheet += r.cssText.replace(/url\("(?!data:)([^"]+)"\)/g, (_, u: string) => `url("${new URL(u, own.href ?? location.href)}")`) + '\n'
      else if (r instanceof CSSLayerBlockRule) take(r.cssRules)
      else if (r instanceof CSSStyleRule && !SKIP.test(r.selectorText)) sheet += forFrame(r.cssText) + '\n'
    }
  }
  take(own.cssRules)
  return (sheet += OWN)
}

/** What the page of a program needs to look like the desktop. */
export function look(scale: { k: number }, locale: string, theme = '') {
  const s = document.documentElement.style, v = (n: string) => s.getPropertyValue(n)
  return {
    css: styles() + forFrame(theme), locale, touch: document.documentElement.classList.contains('touch'),
    vars: { '--zoom': String(scale.k), '--k': '1', '--glyph': String(Number(v('--glyph')) / scale.k), '--ui': v('--ui'), '--plain': v('--plain'), '--mono': v('--mono'), '--drop': v('--drop') },
  }
}
