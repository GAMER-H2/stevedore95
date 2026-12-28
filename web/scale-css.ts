// Applies src/lib/look/scale-css.ts to all styles while building, and puts them in a cascade layer: that way the styles of
// themes, which are in none, win without having to know how the desktop's own are written.
import type { Plugin } from 'vite'
import { scaleCss } from './src/lib/look/scale-css'

const layer = (name: string, css: string) => {
  const at = css.lastIndexOf('@import')
  const top = at < 0 ? 0 : css.indexOf(';', at) + 1 // imports have to stay in front
  return `${css.slice(0, top)}\n@layer ${name} {\n${css.slice(top)}\n}`
}

export const scaling: Plugin = {
  name: 'scaling',
  enforce: 'pre',
  transform(code, id) {
    if (/xterm\.css$/.test(id)) return { code: layer('vendor', code), map: null }
    if (!/[/\\]src[/\\]/.test(id) || !/(\.css$|type=style)/.test(id) || /[/\\]node_modules[/\\]/.test(id)) return
    const css = scaleCss(code)
    // CodeMirror adds its styles while running, outside of any layer, so the ones that change them can't be in one.
    if (/Editor\.svelte|[/\\]fonts[/\\]/.test(id)) return { code: css, map: null }
    return { code: layer('base', css), map: null }
  },
}
/** The same for fixed styles on elements in components. */
export const scalingMarkup = {
  markup: ({ content }: { content: string }) => ({ code: content.replace(/( style=")([^"{}]*)(")/g, (_, a: string, css: string, z: string) => a + scaleCss(css) + z) }),
}
