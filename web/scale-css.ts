// Lets one stylesheet serve every size of the desktop: while building, lengths such as "8px" become
// "8 times --k, on a whole pixel". Lines of 1 and 2 pixels stay as thin as they are. See src/lib/scale.ts.
import type { Plugin } from 'vite'

/** Sizes of small drawings are a number of their own pixels (--glyph) already. */
const LENGTH = /(?<![\w.#'"-])(-?\d*\.?\d+)px\b(?!\s*\*\s*var\(--glyph\))/g
const thin = (n: string) => Math.abs(Number(n)) <= 2
const whole = (css: string) => css.replace(LENGTH, (all, n: string) => (thin(n) ? all : `round(calc(${n}px * var(--k)), 1px)`))
/** The size of letters has to match their font exactly, also when that is half a pixel. */
const letters = (css: string) => css.replace(/(\/?)(?<![\w.#'"-])(-?\d*\.?\d+)px\b/g, (_, line: string, n: string) => (line ? `/round(calc(${n}px * var(--k)), 1px)` : `calc(${n}px * var(--k))`))

export const scaleCss = (css: string) =>
  css.replace(/\b(font(?:-size)?:)([^;}]*)|([\w-]+:)([^;{}]*)/g, (_, font, a, name, b) => (font ? font + letters(a) : name + whole(b)))

export const scaling: Plugin = {
  name: 'scaling',
  enforce: 'pre',
  transform(code, id) {
    if (!/[/\\]src[/\\]/.test(id) || !/(\.css$|type=style)/.test(id)) return
    return { code: scaleCss(code), map: null }
  },
}
/** The same for fixed styles on elements in components. */
export const scalingMarkup = {
  markup: ({ content }: { content: string }) => ({ code: content.replace(/( style=")([^"{}]*)(")/g, (_, a: string, css: string, z: string) => a + scaleCss(css) + z) }),
}
