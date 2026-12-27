// Applies the size from scale.ts to the page, and follows the browser's zoom.
import { language } from './i18n'
import { fit, lineOf } from './scale'

/** Many characters are drawn differently in China and Japan. Korean is in both fonts. */
const east = language === 'zh' || (language !== 'ja' && navigator.languages.find((l) => /^(ja|zh)/.test(l))?.startsWith('zh')) ? 'zh' : 'ja'
const KEY = 's95-size' // for this browser only: another computer has another display
const stored = () => Number(localStorage.getItem(KEY)) || 1

export const scale = $state({
  size: stored(), u: 1, em: 11,
  /** Screen pixels for each pixel of the page. */
  line: 1,
  /** Pixels of the page for each pixel of the design. */
  k: 1,
  /** Browser pixels for each pixel of the page. Mouse positions have to be divided by this. */
  z: 1,
  /** The font for Chinese, Japanese and Korean. */
  east: '',
  /** The page. */
  w: innerWidth, h: innerHeight,
})
/** A length of the design on the page, the same as in the styles. */
export const d = (n: number) => Math.round(n * scale.k)

/** The button of a drop-down list, drawn to fit. */
function drop(glyph: number) {
  const w = d(16), h = d(17), l = 1
  const gx = Math.floor((w - l - 7 * glyph) / 2), gy = Math.floor((h - l - 4 * glyph) / 2)
  const box = (c: string, x: number, y: number, a: number, b: number) => `<path fill='${c}' d='M${x} ${y}h${a}v${b}h-${a}z'/>`
  const art = box('#000', 0, 0, w, h) + box('#fff', 0, 0, w - l, h - l) + box('#808080', l, l, w - 2 * l, h - 2 * l) + box('#c0c0c0', l, l, w - 3 * l, h - 3 * l)
    + `<path transform='translate(${gx} ${gy}) scale(${glyph})' d='M0 0h7v1H6v1H5v1H4v1H3V3H2V2H1V1H0z'/>`
  return `url("data:image/svg+xml,${encodeURIComponent(`<svg xmlns='http://www.w3.org/2000/svg' width='${w}' height='${h}' shape-rendering='crispEdges'>${art}</svg>`)}")`
}

/** Firefox draws lines between pixels with zoom; Chromium does so with a transform. */
const how = CSS.supports('-moz-appearance', 'none') ? 'transform' : 'zoom'

function measure() {
  const ratio = devicePixelRatio || 1
  const { u, em } = fit(ratio, scale.size, matchMedia('(pointer: coarse)').matches)
  const line = lineOf(u), k = u / line, z = line / ratio, w = Math.ceil(innerWidth / z - 0.01), h = Math.ceil(innerHeight / z - 0.01)
  Object.assign(scale, { east: `'W95 ${east} ${em}'`, u, em, line, k, z, w, h })
  const glyph = Math.floor(u + 0.4) / line
  const root = document.documentElement
  const signs = language === 'wingdings' ? `'W95 Wingdings ${em}', ` : ''
  const vars = {
    '--web': signs || ' ',
    '--plain': `'W95 ${em}', ${scale.east}`, '--mono': `'W95 Mono ${em}', ${scale.east}`,
    '--ui': `${signs}'W95 ${em}', ${scale.east}`,
    '--k': k, '--glyph': glyph, '--vh': `${h}px`, '--drop': drop(glyph),
  }
  for (const [k, v] of Object.entries(vars)) root.style.setProperty(k, String(v))
  // A whole number of pixels, or everything on the right would be a little off.
  const app = document.getElementById('app')!
  Object.assign(app.style, { width: `${w}px`, height: `${h}px`, [how]: z === 1 ? '' : how === 'zoom' ? String(z) : `scale(${z})` })
  // The page has no fixed relation to the browser's width any more, so media queries can't be used for this.
  for (const n of [420, 480, 560, 620, 760]) root.classList.toggle(`w${n}`, w / k <= n)
  for (const n of [450, 700]) root.classList.toggle(`h${n}`, h / k <= n)
}

export function setSize(size: number) {
  localStorage.setItem(KEY, String(size))
  scale.size = size
  measure()
}

/** Moving to another display changes the ratio without a resize. */
function watch() {
  matchMedia(`(resolution: ${devicePixelRatio}dppx)`).addEventListener('change', () => (measure(), watch()), { once: true })
}
measure()
watch()
addEventListener('resize', measure)
