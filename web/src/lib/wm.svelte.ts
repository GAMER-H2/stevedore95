// The window manager: which windows are open, where, and in what order.
import type { IconName } from '../ui/icons'

export type AppName =
  | 'explorer' | 'terminal' | 'settings' | 'browser' | 'notepad' | 'picture' | 'properties'
  | 'compose' | 'monitor' | 'job' | 'format' | 'mount' | 'pool' | 'health'

export interface Win {
  id: number
  app: AppName
  title: string
  icon: IconName
  props: Record<string, any>
  x: number; y: number; w: number; h: number; z: number
  min: boolean; max: boolean; fixed: boolean
  /** Return false to keep the window open, e.g. for unsaved changes. */
  beforeClose?: () => boolean | Promise<boolean>
}

const defaults: Record<AppName, { title: string; icon: IconName; w: number; h: number; fixed?: boolean }> = {
  explorer: { title: 'My Computer', icon: 'computer', w: 720, h: 480 },
  terminal: { title: 'Terminal', icon: 'terminal', w: 680, h: 420 },
  settings: { title: 'Settings', icon: 'settings', w: 520, h: 470 },
  browser: { title: 'Internet Explorer', icon: 'ie', w: 860, h: 600 },
  notepad: { title: 'Notepad', icon: 'notepad', w: 620, h: 440 },
  picture: { title: 'Picture', icon: 'picture', w: 560, h: 440 },
  properties: { title: 'Properties', icon: 'crate', w: 400, h: 440, fixed: true },
  compose: { title: 'Compose Editor', icon: 'notepad', w: 700, h: 540 },
  monitor: { title: 'System Monitor', icon: 'monitor', w: 460, h: 440 },
  job: { title: 'Working...', icon: 'settings', w: 460, h: 300 },
  format: { title: 'Format', icon: 'disk', w: 360, h: 390, fixed: true },
  mount: { title: 'Mount Disk', icon: 'disk', w: 380, h: 250, fixed: true },
  pool: { title: 'Storage Pool Wizard', icon: 'pool', w: 540, h: 430, fixed: true },
  health: { title: 'Disk Health', icon: 'disk', w: 340, h: 300, fixed: true },
}

export const TASKBAR = 30
export const wm = $state({ windows: [] as Win[], active: 0, start: false })

let nextId = 1
let topZ = 1

export function open(app: AppName, props: Record<string, any> = {}, over: Partial<Pick<Win, 'title' | 'icon'>> = {}): Win {
  const d = defaults[app]
  const vw = innerWidth, vh = innerHeight - TASKBAR
  const w = Math.min(d.w, vw), h = Math.min(d.h, vh)
  const step = (wm.windows.length % 8) * 24
  wm.windows.push({
    id: nextId++, app, title: over.title ?? d.title, icon: over.icon ?? d.icon, props, w, h, z: 0, min: false,
    max: vw < 700 && !d.fixed, fixed: !!d.fixed,
    x: Math.max(0, Math.min((vw - w) / 2 - 60 + step, vw - w)), y: Math.max(0, Math.min((vh - h) / 2 - 70 + step, vh - h)),
  })
  const win = wm.windows.at(-1)!
  focus(win)
  return win
}

/** Opens the app, or brings it forward if a window for the same thing is already open. */
export function openOnce(app: AppName, props: Record<string, any> = {}, over: Partial<Pick<Win, 'title' | 'icon'>> = {}, key?: string): Win {
  const found = wm.windows.find((w) => w.app === app && (!key || w.props[key] === props[key]))
  if (found) {
    focus(found)
    return found
  }
  return open(app, props, over)
}

export function focus(w: Win) {
  w.min = false
  w.z = ++topZ
  wm.active = w.id
}

function activateTop() {
  const top = wm.windows.filter((w) => !w.min).sort((a, b) => b.z - a.z)[0]
  wm.active = top?.id ?? 0
}

export function minimise(w: Win) {
  w.min = true
  activateTop()
}

export async function close(w: Win) {
  if (w.beforeClose && !(await w.beforeClose())) return
  const i = wm.windows.findIndex((x) => x.id === w.id)
  if (i >= 0) wm.windows.splice(i, 1)
  activateTop()
}

export function showDesktop() {
  const any = wm.windows.some((w) => !w.min)
  for (const w of wm.windows) w.min = any
  activateTop()
}
