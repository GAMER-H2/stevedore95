// Themes change the look of everything: their styles (after the desktop's own), icons, logo and Start menu.
// docs/themes.md describes them. Windows 95 is the look without any.
import { get, q } from '../api'
import type { IconName } from '../../ui/icons'
import { measure } from './scale.svelte'
import { themeCss } from './scale-css'
import type { ThemeView } from '../types'

const KEY = 's95-theme' // for the page to log on, and so that the desktop has its look from the first moment
const KEPT = 's95-theme-data'
const none = { id: '', icons: {} as Record<string, string>, title: '', background: '#008080', startMenu: '95' as ThemeView['startMenu'], windows: '95' as ThemeView['windows'], css: '' }

export const theme = $state({ ...none, /** Counts up with every change. */ stamp: 0 })

let sheet: HTMLStyleElement | undefined
let wanted: string | null = null

function show(t: typeof none) {
  if (!sheet) document.head.append((sheet = document.createElement('style')))
  if (sheet.textContent !== t.css) sheet.textContent = t.css
  document.documentElement.dataset.theme = t.id || 'windows-95'
  Object.assign(theme, t, { stamp: theme.stamp + 1 })
  measure()
}

async function load(id: string): Promise<typeof none> {
  const v = await get<ThemeView>(`/themes/${q(id)}`)
  const css = await Promise.all(v.css.map(async (path) => {
    const at = new URL(path, location.href).href, r = await fetch(at)
    if (!r.ok) throw new Error(r.statusText)
    return themeCss(await r.text(), at)
  }))
  return { id, icons: v.icons, title: v.title, background: v.background, startMenu: v.startMenu, windows: v.windows, css: css.join('\n') }
}

/** Changes the look. With again, also if it is the same theme: it may have a new version. */
export async function useTheme(id: string, again = false) {
  if (id === wanted && !again) return
  wanted = id
  localStorage.setItem(KEY, id)
  if (!id) {
    localStorage.removeItem(KEPT)
    return show(none)
  }
  let kept: typeof none | null = null
  try {
    kept = JSON.parse(localStorage.getItem(KEPT) ?? 'null')
  } catch { /* it is loaded below */ }
  if (kept?.id === id && theme.id !== id) show({ ...none, ...kept })
  try {
    const t = await load(id)
    if (wanted !== id) return
    if (JSON.stringify(t) !== JSON.stringify(kept) || theme.id !== id) show(t)
    try {
      localStorage.setItem(KEPT, JSON.stringify(t))
    } catch { /* too large to keep: it is loaded each time */ }
  } catch (e) {
    if (wanted !== id) return
    // Removed, or the server can't be reached. Then it is tried again when the desktop opens.
    if ((e as { status?: number }).status === 404) {
      localStorage.removeItem(KEPT)
      show(none)
    } else wanted = null
  }
}

/** Before anything is shown. The theme of the last time is there at once, unless this browser doesn't know it yet. */
export async function startTheme() {
  const id = localStorage.getItem(KEY)
  if (!id) return void (wanted = '')
  const done = useTheme(id)
  if (!theme.id) await Promise.race([done, new Promise((r) => setTimeout(r, 3000))])
}

/** The picture a theme has for an icon. */
export const themeIcon = (name: IconName, size: number): string | undefined => (size <= 20 && theme.icons['16/' + name]) || theme.icons[name]
