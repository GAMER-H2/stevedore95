// Applies the size from scale.ts to the page, and follows the browser's zoom.
import { language } from '../i18n'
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
  /** The taskbar, and the font of terminals, which depend on the theme. */
  bar: 30, mono: { family: '', size: 11 },
  /** The page. */
  w: innerWidth, h: innerHeight,
  /** Used with fingers: a phone or a tablet. */
  touch: false,
  /** The keyboard of the phone is open, and takes a part of the page. */
  typing: false,
})
/** A length of the design on the page, the same as in the styles. */
export const d = (n: number) => Math.round(n * scale.k)

/** The button of a drop-down list, drawn to fit. */
function drop(glyph: number) {
  const w = d(16), h = d(17), l = 1
  const gx = Math.floor((w - l - 7 * glyph) / 2), gy = Math.floor((h - l - 4 * glyph) / 2)
  const css = getComputedStyle(document.documentElement), v = (n: string, or: string) => css.getPropertyValue(n).trim() || or
  const face = v('--face', '#c0c0c0'), hi = v('--hi', '#fff'), text = v('--text', '#000')
  const box = (c: string, x: number, y: number, a: number, b: number) => `<path fill='${c}' d='M${x} ${y}h${a}v${b}h-${a}z'/>`
  const art = box(v('--dark', '#000'), 0, 0, w, h) + box(hi, 0, 0, w - l, h - l) + box(v('--shadow', '#808080'), l, l, w - 2 * l, h - 2 * l) + box(face, l, l, w - 3 * l, h - 3 * l)
    + `<path fill='${text}' transform='translate(${gx} ${gy}) scale(${glyph})' d='M0 0h7v1H6v1H5v1H4v1H3V3H2V2H1V1H0z'/>`
  return `url("data:image/svg+xml,${encodeURIComponent(`<svg xmlns='http://www.w3.org/2000/svg' width='${w}' height='${h}' shape-rendering='crispEdges'>${art}</svg>`)}")`
}

/** Firefox draws lines between pixels with zoom; Chromium does so with a transform. */
const how = CSS.supports('-moz-appearance', 'none') ? 'transform' : 'zoom'

const coarse = matchMedia('(pointer: coarse)')
/** The highest the page was at this width: keyboards make it lower, or lie over it (visualViewport). */
let tall = { w: 0, h: 0 }
function height(touch: boolean) {
  const seen = visualViewport ? Math.round(visualViewport.height * visualViewport.scale) : innerHeight
  const h = touch && innerHeight - seen > 100 ? seen : innerHeight
  tall = { w: innerWidth, h: Math.max(h, tall.w === innerWidth ? tall.h : 0) }
  return { h, typing: touch && tall.h - h > 100 }
}

export function measure() {
  const ratio = devicePixelRatio || 1, touch = coarse.matches, room = height(touch)
  const { u, em } = fit(ratio, scale.size, touch)
  const line = lineOf(u), k = u / line, z = line / ratio, w = Math.ceil(innerWidth / z - 0.01), h = Math.ceil(room.h / z - 0.01)
  Object.assign(scale, { east: `'W95 ${east} ${em}'`, u, em, line, k, z, w, h, touch, typing: room.typing })
  const glyph = Math.floor(u + 0.4) / line
  const root = document.documentElement
  root.classList.toggle('touch', touch)
  const signs = language === 'wingdings' ? `'W95 Wingdings ${em}', ` : ''
  const vars = {
    '--web': signs || ' ',
    '--plain': `var(--font, 'W95 ${em}'), ${scale.east}`, '--mono': `var(--font-mono, 'W95 Mono ${em}'), ${scale.east}`,
    '--ui': `${signs}var(--font, 'W95 ${em}'), ${scale.east}`,
    '--k': k, '--glyph': glyph, '--sign': touch ? Math.round(u * 1.5) / line : glyph, '--vh': `${h}px`, '--drop': drop(glyph),
  }
  for (const [k, v] of Object.entries(vars)) root.style.setProperty(k, String(v))
  // A whole number of pixels, or everything on the right would be a little off.
  const app = document.getElementById('app')!
  Object.assign(app.style, { width: `${w}px`, height: `${h}px`, [how]: z === 1 ? '' : how === 'zoom' ? String(z) : `scale(${z})` })
  // The page has no fixed relation to the browser's width any more, so media queries can't be used for this.
  for (const n of [420, 480, 560, 620, 760]) root.classList.toggle(`w${n}`, w / k <= n)
  for (const n of [450, 700]) root.classList.toggle(`h${n}`, h / k <= n)
  const probe = document.createElement('div')
  probe.style.cssText = 'position: absolute; visibility: hidden; height: var(--taskbar); font: var(--mono-font-size)/1 var(--mono)'
  app.append(probe)
  const seen = getComputedStyle(probe)
  Object.assign(scale, { bar: probe.offsetHeight || d(30), mono: { family: seen.fontFamily, size: parseFloat(seen.fontSize) || d(11) } })
  probe.remove()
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
coarse.addEventListener('change', measure)
// An iPhone draws its keyboard over the page, and moves the page to show the field. The desktop makes room instead.
visualViewport?.addEventListener('resize', () => scale.touch && measure())
visualViewport?.addEventListener('scroll', () => scale.touch && visualViewport!.scale === 1 && scrollTo(0, 0))
// It also zooms in on fields with small letters, unless it is told not to. Pinching still works there.
if (/iP(hone|od|ad)/.test(navigator.platform) || (navigator.platform === 'MacIntel' && navigator.maxTouchPoints > 1))
  document.querySelector<HTMLMetaElement>('meta[name=viewport]')!.content += ', maximum-scale=1'
