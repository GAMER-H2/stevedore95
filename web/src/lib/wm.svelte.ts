// The window manager: which windows are open, where, and in what order.
import type { IconName } from '../ui/icons'
import { d as px, scale } from './scale.svelte'
import { flip, grow, ids, insert, layout, neighbour, remove, swap, type Rect, type Side, type Tree } from './tiling'

export type AppName =
  | 'explorer' | 'terminal' | 'settings' | 'browser' | 'notepad' | 'viewer' | 'properties'
  | 'compose' | 'monitor' | 'job' | 'format' | 'mount' | 'pool' | 'health' | 'tasks' | 'account' | 'picker' | 'mines'
  | 'folder' | 'sharing' | 'share' | 'backups' | 'backup' | 'restore' | 'pc' | 'protect' | 'raid' | 'replace' | 'setup' | 'alerts' | 'updater' | 'calendar'

export interface Win {
  id: number
  app: AppName
  title: string
  icon: IconName
  props: Record<string, any>
  x: number; y: number; w: number; h: number; z: number
  min: boolean; max: boolean; fixed: boolean
  /** Kept out of auto-tiling. */
  float: boolean
  /** Where it was before a shortcut moved it. */
  before?: Rect
  /** Return false to keep the window open, e.g. for unsaved changes. */
  beforeClose?: () => boolean | Promise<boolean>
}

const defaults: Record<AppName, { title: string; icon: IconName; w: number; h: number; fixed?: boolean }> = {
  explorer: { title: 'My Computer', icon: 'computer', w: 720, h: 480 },
  terminal: { title: 'Terminal', icon: 'terminal', w: 680, h: 420 },
  settings: { title: 'Settings', icon: 'settings', w: 660, h: 600 },
  browser: { title: 'Internet Explorer', icon: 'ie', w: 860, h: 600 },
  notepad: { title: 'Notepad', icon: 'notepad', w: 700, h: 500 },
  viewer: { title: 'Preview', icon: 'picture', w: 720, h: 540 },
  properties: { title: 'Properties', icon: 'crate', w: 400, h: 440, fixed: true },
  compose: { title: 'Compose Editor', icon: 'notepad', w: 700, h: 540 },
  monitor: { title: 'System Monitor', icon: 'monitor', w: 460, h: 440 },
  tasks: { title: 'Task Manager', icon: 'tasks', w: 640, h: 460 },
  account: { title: 'User', icon: 'user', w: 440, h: 380, fixed: true },
  picker: { title: 'Open', icon: 'folder', w: 420, h: 400, fixed: true },
  mines: { title: 'Minesweeper', icon: 'mines', w: 208, h: 300, fixed: true },
  job: { title: 'Working...', icon: 'settings', w: 460, h: 300 },
  format: { title: 'Format', icon: 'disk', w: 360, h: 390, fixed: true },
  mount: { title: 'Mount Disk', icon: 'disk', w: 380, h: 250, fixed: true },
  pool: { title: 'Merged Drive Wizard', icon: 'pool', w: 560, h: 450, fixed: true },
  folder: { title: 'Browse for Folder', icon: 'folder', w: 360, h: 380, fixed: true },
  sharing: { title: 'File Sharing', icon: 'share', w: 620, h: 420 },
  share: { title: 'Share a Folder', icon: 'share', w: 420, h: 400, fixed: true },
  backups: { title: 'Backups', icon: 'backup', w: 680, h: 440 },
  backup: { title: 'New Backup', icon: 'backup', w: 480, h: 560, fixed: true },
  restore: { title: 'Restore Files', icon: 'backup', w: 420, h: 360, fixed: true },
  pc: { title: 'Add a Computer', icon: 'computer', w: 520, h: 480, fixed: true },
  protect: { title: 'Disk Protection', icon: 'shield', w: 620, h: 500 },
  raid: { title: 'New RAID Array', icon: 'shield', w: 480, h: 500, fixed: true },
  replace: { title: 'Replace a Disk', icon: 'disk', w: 440, h: 340, fixed: true },
  setup: { title: 'Storage Setup Wizard', icon: 'pool', w: 600, h: 480, fixed: true },
  updater: { title: 'Updater', icon: 'update', w: 560, h: 560 },
  calendar: { title: 'Calendar', icon: 'calendar', w: 372, h: 392, fixed: true },
  alerts: { title: 'Alerts', icon: 'warning', w: 540, h: 420 },
  health: { title: 'Disk Health', icon: 'disk', w: 360, h: 300, fixed: true },
}

export const wm = $state({
  windows: [] as Win[], active: 0, start: false,
  /** Start search: null when closed, or what was typed to open it. */
  search: null as string | null,
  tiling: false,
  tree: null as Tree | null,
  /** The desktop without the taskbar. */
  area: { x: 0, y: 0, w: scale.w, h: scale.h - px(30) } as Rect,
  /** The outline shown while a window is moved or resized. */
  ghost: null as Rect | null,
})

const tiles = $derived(wm.tiling && wm.area.w >= px(700) ? layout(wm.tree, wm.area) : new Map<number, Rect>())
/** Where auto-tiling puts a window, or undefined if it floats. */
export const tileOf = (w: Win): Rect | undefined => tiles.get(w.id)
export const rectOf = (w: Win): Rect => (w.max ? wm.area : (tiles.get(w.id) ?? { x: w.x, y: w.y, w: w.w, h: w.h }))

let nextId = 1
let topZ = 1

export function open(app: AppName, props: Record<string, any> = {}, over: Partial<Pick<Win, 'title' | 'icon'>> = {}): Win {
  const d = defaults[app]
  const { w: vw, h: vh } = wm.area
  const w = Math.min(px(d.w), vw), h = Math.min(px(d.h), vh)
  const step = (wm.windows.length % 8) * px(24)
  wm.windows.push({
    id: nextId++, app, title: over.title ?? d.title, icon: over.icon ?? d.icon, props, w, h, z: 0, min: false,
    max: vw < px(700) && !d.fixed, fixed: !!d.fixed, float: !!d.fixed || app === 'job',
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

/** Brings the tree in line with the open windows. New ones split the focused window. */
function retile() {
  if (!wm.tiling) return
  const want = wm.windows.filter((w) => !w.float && !w.min).map((w) => w.id)
  let tree = wm.tree
  for (const id of ids(tree)) if (!want.includes(id)) tree = remove(tree, id)
  // Without room for another tile, a window floats until there is.
  for (const id of want) if (!ids(tree).includes(id)) tree = insert(tree, id, wm.active, wm.area) ?? tree
  wm.tree = tree
}

export function setTiling(on: boolean) {
  if (on === wm.tiling) return
  wm.tiling = on
  wm.tree = null
  if (on) for (const w of wm.windows) w.max = false
  retile()
}

export function focus(w: Win) {
  w.min = false
  retile()
  w.z = ++topZ
  wm.active = w.id
}

/** After the desktop changed: no window may be out of reach. With grow, the size of everything changed, and windows also have to fit. */
export function keepInside(grow?: number) {
  const a = wm.area
  for (const w of wm.windows) {
    if (grow) for (const s of ['x', 'y', 'w', 'h'] as const) w[s] = Math.round(w[s] * grow)
    if (grow) Object.assign(w, { w: Math.min(w.w, a.w), h: Math.min(w.h, a.h), before: undefined })
    Object.assign(w, {
      x: Math.max(grow ? 0 : px(60) - w.w, Math.min(w.x, a.w - (grow ? w.w : px(60)))),
      y: Math.max(0, Math.min(w.y, a.h - (grow ? w.h : px(20)))),
    })
  }
}

function activateTop() {
  const top = wm.windows.filter((w) => !w.min).sort((a, b) => b.z - a.z)[0]
  wm.active = top?.id ?? 0
}

export function minimise(w: Win) {
  w.min = true
  retile()
  activateTop()
}

export async function close(w: Win) {
  if (w.beforeClose && !(await w.beforeClose())) return
  const i = wm.windows.findIndex((x) => x.id === w.id)
  if (i >= 0) wm.windows.splice(i, 1)
  retile()
  activateTop()
}

export function showDesktop() {
  const any = wm.windows.some((w) => !w.min)
  for (const w of wm.windows) w.min = any
  retile()
  activateTop()
}

// --- moving windows without the mouse

function place(w: Win, r: Rect) {
  w.before ??= { x: w.x, y: w.y, w: w.w, h: w.h }
  w.max = false
  Object.assign(w, w.fixed ? { x: r.x, y: r.y } : r)
}

export function centre(w: Win) {
  if (tileOf(w)) toggleFloat(w) // a tile has no centre to go to
  const a = wm.area
  place(w, { x: Math.max(0, Math.round((a.w - w.w) / 2)), y: Math.max(0, Math.round((a.h - w.h) / 2)), w: Math.min(w.w, a.w), h: Math.min(w.h, a.h) })
}

export function restore(w: Win) {
  if (w.max) w.max = false
  else if (w.before) {
    Object.assign(w, w.before)
    w.before = undefined
  }
}

/** Half the screen; or, for a tile, trade places with the window on that side. */
export function snap(w: Win, side: Side) {
  if (tileOf(w)) {
    const other = neighbour(tiles, w.id, side)
    if (other !== undefined) swapTiles(w.id, other)
    w.max = false
    return
  }
  if (w.fixed) return
  const { w: W, h: H } = wm.area
  const hw = Math.floor(W / 2), hh = Math.floor(H / 2)
  place(w, { left: { x: 0, y: 0, w: hw, h: H }, right: { x: W - hw, y: 0, w: hw, h: H }, up: { x: 0, y: 0, w: W, h: hh }, down: { x: 0, y: H - hh, w: W, h: hh } }[side])
}

export function swapTiles(a: number, b: number) {
  if (wm.tree) wm.tree = swap(wm.tree, a, b)
}

export function resizeBy(w: Win, sign: 1 | -1) {
  if (tileOf(w)) return void (wm.tree = grow(wm.tree!, w.id, sign * 0.05))
  if (w.fixed || w.max) return
  const width = Math.max(px(240), Math.min(wm.area.w, w.w + sign * 60)), height = Math.max(px(140), Math.min(wm.area.h, w.h + sign * 45))
  place(w, {
    x: Math.round(Math.max(0, Math.min(wm.area.w - width, w.x - (width - w.w) / 2))), y: Math.round(Math.max(0, Math.min(wm.area.h - height, w.y - (height - w.h) / 2))), w: width, h: height,
  })
}

export function toggleFloat(w: Win) {
  if (!wm.tiling || w.fixed) return
  w.float = !w.float
  w.max = false
  if (!w.float) {
    // Split another window, not the one that is moving in.
    const top = wm.windows.filter((x) => !x.min && x.id !== w.id && tileOf(x)).sort((a, b) => b.z - a.z)[0]
    wm.active = top?.id ?? 0
  }
  retile()
  wm.active = w.id
}

export function flipSplit(w: Win) {
  if (tileOf(w)) wm.tree = flip(wm.tree!, w.id)
}

export function cycle(step: 1 | -1) {
  const list = wm.windows.filter((w) => !w.min)
  if (!list.length) return
  const i = list.findIndex((w) => w.id === wm.active)
  focus(list[i < 0 ? 0 : (i + step + list.length) % list.length]!)
}

export function focusSide(side: Side) {
  const shown = wm.windows.filter((w) => !w.min)
  const id = neighbour(new Map(shown.map((w) => [w.id, rectOf(w)])), wm.active, side)
  const w = shown.find((x) => x.id === id)
  if (w) focus(w)
}
