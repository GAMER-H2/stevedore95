// Lets one stylesheet serve every size of the desktop: lengths such as "8px" become "8 times --k, on a whole
// pixel". Lines of 1 and 2 pixels stay as thin as they are. The styles of the desktop go through this while
// building (../../scale-css.ts), and those of themes when they are loaded.

/** Sizes of small drawings are a number of their own pixels (--glyph) already. */
const LENGTH = /(?<![\w.#'"-])(-?\d*\.?\d+)px\b(?!\s*\*\s*var\(--glyph\))/g
const thin = (n: string) => Math.abs(Number(n)) <= 2
const whole = (css: string) => css.replace(LENGTH, (all, n: string) => (thin(n) ? all : `round(calc(${n}px * var(--k)), 1px)`))
/** The size of letters has to match their font exactly, also when that is half a pixel. */
const letters = (css: string) => css.replace(/(\/?)(?<![\w.#'"-])(-?\d*\.?\d+)px\b/g, (_, line: string, n: string) => (line ? `/round(calc(${n}px * var(--k)), 1px)` : `calc(${n}px * var(--k))`))

export const scaleCss = (css: string) =>
  css.replace(/\b(font(?:-size)?:)([^;}]*)|([\w-]+:)([^;{}]*)/g, (_, font, a, name, b) => (font ? font + letters(a) : name + whole(b)))

const KEEP = /url\(\s*(?:"((?:[^"\\]|\\.)*)"|'((?:[^'\\]|\\.)*)'|([^"')\s]*))\s*\)|"(?:[^"\\\n]|\\.)*"|'(?:[^'\\\n]|\\.)*'|@(?:media|container|supports)[^{;]*/g

/** The styles of a theme, from the address they were loaded from. Other files are looked for next to it, and only there. */
export function themeCss(css: string, from: string) {
  const kept: string[] = []
  const bare = css.replace(/\/\*[\s\S]*?\*\//g, '').replace(/@import[^;]*;/g, '').replace(KEEP, (all, a?: string, b?: string, c?: string) => {
    let text = all
    if (/^url\(/.test(all)) {
      const at = (a ?? b ?? c ?? '').trim()
      const to = /^data:/i.test(at) ? at : at.startsWith('#') ? at : inside(at, from)
      text = `url("${to.replace(/"/g, '%22')}")`
    }
    return `\u0001${kept.push(text) - 1}\u0002`
  })
  return scaleCss(bare).replace(/\u0001(\d+)\u0002/g, (_, n) => kept[Number(n)]!)
}
/** Empty for an address outside of the theme. */
function inside(name: string, from: string) {
  const root = new URL(from.split('/').slice(0, from.split('/').indexOf('themes') + 3).join('/') + '/')
  try {
    const to = new URL(name, from)
    return to.href.startsWith(root.href) ? to.href : ''
  } catch {
    return ''
  }
}
