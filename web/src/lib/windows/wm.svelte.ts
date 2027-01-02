// The window manager: which windows are open, where, and in what order.
import type { IconName } from '../../ui/icons'
import { appWindows, type AppName } from './apps'
import { d as px, scale } from '../look/scale.svelte'
import { flip, grow, ids, insert, layout, neighbour, remove, swap, type Rect, type Side, type Tree } from './tiling'

export interface Win {
  id: number
  app: AppName
  title: string
  icon: IconName
  /** A picture instead of the icon (AppIcon.svelte). */
  image?: string
  props: Record<string, any>
  x: number; y: number; w: number; h: number; z: number
  min: boolean; max: boolean; fixed: boolean
  /** Kept out of auto-tiling. */
  float: boolean
  /** Where it was before a shortcut moved it. */
  before?: Rect
  /** Return false to keep the window open, e.g. for unsaved changes. */
  beforeClose?: () => boolean | Promise<boolean>
  /** The back and forward buttons of the mouse. */
  nav?: (back: boolean) => void
  /** What to open it with when the session comes back, if that isn't its props. Nothing if it can't. */
  keep?: () => Record<string, unknown> | null
  /** Called once it was closed, rather than left behind with the page. */
  closed?: () => void
}

export const wm = $state({
  windows: [] as Win[], active: 0, start: false,
  /** Start search: null when closed, or what was typed to open it. */
  search: null as string | null,
  tiling: false,
  tree: null as Tree | null,
  /** The desktop without the taskbar. */
  area: { x: 0, y: 0, w: scale.w, h: scale.h - scale.bar } as Rect,
  /** How much the frame of a window is larger than that of Windows 95, which all sizes were made for. */
  extra: [0, 0] as [number, number],
  /** The outline shown while a window is moved or resized. */
  ghost: null as Rect | null,
  /** Where windows of graphical programs were, by their ID, until those come back. */
  places: {} as Record<number, Pick<Win, 'x' | 'y' | 'w' | 'h' | 'z' | 'min' | 'max' | 'title'>>,
  /** Where the window being moved would snap to. */
  snap: null as Rect | null,
})

const tiles = $derived(wm.tiling && wm.area.w >= px(700) ? layout(wm.tree, wm.area) : new Map<number, Rect>())
/** Where auto-tiling puts a window, or undefined if it floats. */
export const tileOf = (w: Win): Rect | undefined => tiles.get(w.id)
export const rectOf = (w: Win): Rect => (w.max ? wm.area : (tiles.get(w.id) ?? { x: w.x, y: w.y, w: w.w, h: w.h }))

let nextId = 1
/** Windows that were just opened, rather than having come back with the page. */
export const fresh = new Set<number>()
let topZ = 1

/** Buttons and fields are higher on a touch screen, so windows made to fit them have to be as well. */
const fingers = () => (scale.touch ? px(24) : 0)

/** What differs from the program's usual window. */
type Over = Partial<Pick<Win, 'title' | 'icon' | 'image' | 'w' | 'h' | 'fixed'>>

export function open(app: AppName, props: Record<string, any> = {}, over: Over = {}): Win {
  const d = { ...appWindows[app], ...over }
  const { w: vw, h: vh } = wm.area
  const w = Math.min(px(d.w) + wm.extra[0], vw), h = Math.min(px(d.h) + wm.extra[1] + (d.fixed ? fingers() : 0), vh)
  const step = (wm.windows.length % 8) * px(24)
  wm.windows.push({
    id: nextId++, app, title: d.title, icon: d.icon, image: d.image, props, w, h, z: 0, min: false,
    max: vw < px(700) && !d.fixed, fixed: !!d.fixed, float: !!d.fixed || app === 'job' || app === 'appUpdates',
    x: Math.max(0, Math.min((vw - w) / 2 - 60 + step, vw - w)), y: Math.max(0, Math.min((vh - h) / 2 - 70 + step, vh - h)),
  })
  const win = wm.windows.at(-1)!
  fresh.add(win.id)
  focus(win)
  return win
}

/** Opens the app, or brings it forward if a window for the same thing is already open. */
export function openOnce(app: AppName, props: Record<string, any> = {}, over: Over = {}, key?: string): Win {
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

/** Says how large the frame of a window is now. */
export function reframe(w: number, h: number) {
  const now: [number, number] = [w - px(6), h - px(25)], [dw, dh] = [now[0] - wm.extra[0], now[1] - wm.extra[1]]
  if (!dw && !dh) return
  wm.extra = now
  for (const x of wm.windows) Object.assign(x, { w: Math.min(x.w + dw, wm.area.w), h: Math.min(x.h + dh, wm.area.h), before: undefined })
  keepInside()
}
/** Sets the size of a window as if it had the frame of Windows 95. */
export function sizeTo(x: Win, w: number | undefined, h: number) {
  if (w) x.w = Math.min(wm.area.w, px(w) + wm.extra[0])
  x.h = Math.min(wm.area.h, px(h) + wm.extra[1] + fingers())
}

/** After the desktop changed: no window may be out of reach. With grow, the size of everything changed, and windows also have to fit. */
export function keepInside(grow?: number) {
  const a = wm.area
  if (grow) wm.extra = [Math.round(wm.extra[0] * grow), Math.round(wm.extra[1] * grow)]
  for (const w of wm.windows) {
    if (grow) for (const s of ['x', 'y', 'w', 'h'] as const) w[s] = Math.round(w[s] * grow)
    if (grow) Object.assign(w, { w: Math.min(w.w, a.w), h: Math.min(w.h, a.h), before: undefined })
    Object.assign(w, {
      x: Math.max(grow ? 0 : px(60) - w.w, Math.min(w.x, a.w - (grow ? w.w : px(60)))),
      y: Math.max(0, Math.min(w.y, a.h - (grow ? w.h : px(20)))),
    })
  }
}

export function snapshot() {
  const windows = wm.windows.map((w) => ({ w, props: w.keep ? w.keep() : appWindows[w.app].lasting ? w.props : null }))
  return {
    active: wm.active, tiling: wm.tiling, tree: wm.tree, extra: wm.extra, k: scale.k,
    places: { ...wm.places, ...Object.fromEntries(wm.windows.filter((w) => w.app === 'viewerWindow').map(({ props, x, y, w, h, z, min, max, title }) => [props.id, { x, y, w, h, z, min, max, title }])) },
    // Titles that belong to the program are left out, as the language may change.
    windows: windows.filter((x) => x.props).map(({ w: { beforeClose, nav, keep, closed, title, ...w }, props }) => ({ ...w, props: props as Record<string, any>, title: title === appWindows[w.app].title ? undefined : title })),
  }
}
export function reopen(s: ReturnType<typeof snapshot>) {
  wm.windows = s.windows.filter((w) => appWindows[w.app]).map((w) => ({ ...w, title: w.title ?? appWindows[w.app].title }))
  Object.assign(wm, { tiling: s.tiling, tree: s.tree, active: s.active, extra: s.extra ?? [0, 0], places: s.places ?? {} })
  nextId = Math.max(0, ...wm.windows.map((w) => w.id)) + 1
  topZ = Math.max(0, ...wm.windows.map((w) => w.z)) + 1
  retile()
  if (!wm.windows.some((w) => w.id === wm.active)) activateTop()
  keepInside(s.k && s.k !== scale.k ? scale.k / s.k : undefined) // the browser may have another size now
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
  w.closed?.()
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

/** Puts a window at the edge it was dragged to. It gets its old place back when it is dragged away again. */
export function dock(w: Win, r: Rect, before: Rect) {
  Object.assign(w, before)
  if (r.w === wm.area.w && r.h === wm.area.h) w.max = true
  else {
    w.before = undefined
    place(w, r)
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
