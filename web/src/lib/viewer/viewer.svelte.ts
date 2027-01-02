// The windows of graphical programs on the server (internal/viewer). One connection carries them all.
import { ticket } from '../api'
import { confirm } from '../dialogs.svelte'
import { pointerName } from './keys'
import { hush, listen, ready } from './sound'
import { t } from '../i18n'
import { follow } from '../jobs.svelte'
import { post } from '../api'
import { showError } from '../dialogs.svelte'
import { d, scale } from '../look/scale.svelte'
import { isAdmin, session } from '../session.svelte'
import type { JobView } from '../types'
import { close, focus, minimise, open, rectOf, tileOf, wm, type Win } from '../windows/wm.svelte'

export interface Look { title: string; icon?: string; name: string; x: number; y: number; w: number; h: number; placed: boolean; fixed: boolean; popup?: number; max: boolean }
export const gui = $state({ views: {} as Record<number, Look>, cursor: 'default' })
const canvases = new Map<number, HTMLCanvasElement>()
/** What was last asked for, or came from the program itself. */
const known = new Map<number, string>()

/** Pixels of the page for each pixel of a program: a whole number on the screen. */
export const mag = () => Math.max(1, Math.floor(scale.u + 0.4)) / scale.line
/** The frame of a window: that of Windows 95, and what a theme or a touch screen adds. */
const edge = () => {
  const [w, h] = wm.extra, side = d(3) + Math.round(w / 2)
  return { x: side, y: d(22) + h - Math.round(w / 2), w: d(6) + w, h: d(25) + h }
}
export const winOf = (id: number) => wm.windows.find((w) => w.app === 'viewerWindow' && w.props.id === id)

export function canvasOf(id: number): HTMLCanvasElement {
  let c = canvases.get(id)
  if (!c) canvases.set(id, (c = Object.assign(document.createElement('canvas'), { width: 1, height: 1 })))
  return c
}

/** The server plays sound where the user is, which this name tells. */
const tab = Math.random().toString(36).slice(2)
let ws: WebSocket | undefined
let timer: ReturnType<typeof setTimeout> | undefined
let wait = 1000
let stopped = true

export function send(T: string, more: Record<string, unknown> = {}) {
  if (ws?.readyState === WebSocket.OPEN) ws.send(JSON.stringify({ T, ...more }))
}

export function start() {
  stopped = false
  const sleep = () => send('sleep', { On: document.hidden })
  const screen = () => tellScreen()
  document.addEventListener('visibilitychange', sleep)
  addEventListener('focus', screen)
  connect()
  return () => {
    stopped = true
    clearTimeout(timer)
    document.removeEventListener('visibilitychange', sleep)
    removeEventListener('focus', screen)
    ws?.close()
    hush()
  }
}

async function connect() {
  if (!isAdmin()) return
  const again = () => {
    if (stopped) return
    clearTimeout(timer)
    timer = setTimeout(connect, wait)
    wait = Math.min(wait * 2, 20_000)
  }
  if (!session.loggedIn) return again()
  let pass: string
  try {
    pass = await ticket()
  } catch {
    return again()
  }
  if (stopped) return
  const sock = (ws = new WebSocket(`${location.protocol === 'https:' ? 'wss' : 'ws'}://${location.host}/api/viewer/desk?desk=${tab}&ticket=${pass}`))
  sock.binaryType = 'arraybuffer'
  let queue = Promise.resolve()
  sock.onopen = () => {
    wait = 1000
    // Windows that are still there come again, at their place.
    for (const id of Object.keys(gui.views)) gone(+id)
    if (document.hidden) send('sleep', { On: true })
    ticket().then((pass) => ws === sock && listen(`/api/viewer/desk?sound=1&desk=${tab}&ticket=${pass}`), () => {})
  }
  sock.onmessage = (e) => {
    // One after the other, as a picture takes a moment to decode.
    queue = queue.then(() => (typeof e.data === 'string' ? hear(JSON.parse(e.data)) : draw(e.data))).catch(console.error)
  }
  sock.onclose = () => {
    if (ws === sock) ws = undefined
    hush()
    again()
  }
}

let said = ''
/** Makes the screen for programs as large as the desktop. */
export function tellScreen() {
  const W = Math.floor(wm.area.w / mag()), H = Math.floor(wm.area.h / mag())
  said = `${W} ${H}`
  if (Object.keys(gui.views).length) send('screen', { W, H })
}

function hear(m: any) {
  switch (m.t) {
    case 'start': return
    case 'win': return shown(m.id, m)
    case 'gone': return gone(m.id)
    case 'raise': return void (winOf(m.id) && focus(winOf(m.id)!))
    case 'min': return void (winOf(m.id) && minimise(winOf(m.id)!))
    case 'cursor': return cursor(m)
    case 'clip': return copy(m.text)
    case 'sound': return ready()
    case 'missing': return void install()
    case 'hung': return void confirm(t`${title(gui.views[m.id])} isn't responding. End it? What isn't saved is lost.`, t`Viewer`, t`End`, 'warning').then((yes) => yes && send('kill', { ID: m.id }))
  }
}
const title = (v?: Look) => v?.title || v?.name || t`Program`

function shown(id: number, m: any) {
  const v: Look = { title: m.title, icon: m.icon, name: m.name, x: m.x, y: m.y, w: m.w, h: m.h, placed: m.placed, fixed: m.fixed, popup: m.popup, max: m.max }
  const before = gui.views[id]
  gui.views[id] = v
  if (v.popup) return
  const size = `${v.w} ${v.h}`, z = mag(), e = edge()
  let win = winOf(id)
  const fits = (w: Win) => {
    // In whole numbers, or the next size would be a pixel too small.
    w.w = Math.min(Math.max(Math.ceil(v.w * z), d(60)) + e.w, wm.area.w)
    w.h = Math.min(Math.ceil(v.h * z) + e.h, wm.area.h)
  }
  if (!win) {
    if (said !== `${Math.floor(wm.area.w / z)} ${Math.floor(wm.area.h / z)}` || Object.keys(gui.views).length === 1) tellScreen()
    win = open('viewerWindow', { id }, { title: title(v), image: v.icon, fixed: v.fixed })
    const cx = win.x + win.w / 2, cy = win.y + win.h / 2
    fits(win)
    if (v.placed) Object.assign(win, { x: Math.round(v.x * z) - e.x, y: Math.round(v.y * z) - e.y })
    else Object.assign(win, { x: Math.round(cx - win.w / 2), y: Math.round(cy - win.h / 2) })
    win.x = Math.max(0, Math.min(win.x, wm.area.w - win.w))
    win.y = Math.max(0, Math.min(win.y, wm.area.h - win.h))
    win.max ||= v.max && !v.fixed
    const old = wm.places[id]
    if (old?.title === win.title) Object.assign(win, old) // where it was before the browser was closed
    delete wm.places[id]
    known.set(id, size)
    return
  }
  win.title = title(v)
  if (v.icon) win.image = v.icon
  if (v.fixed !== before?.fixed) win.fixed = v.fixed
  if (v.max !== before?.max && !win.fixed) win.max = v.max
  if (size !== known.get(id) && !win.max && !tileOf(win)) fits(win) // the program changed it
  known.set(id, size)
}

function gone(id: number) {
  delete gui.views[id]
  canvases.delete(id)
  known.delete(id)
  const win = winOf(id)
  if (!win) return
  win.beforeClose = undefined
  close(win)
}

/** Tells a program where its window is and how large. room is the element it is shown in. */
export function place(id: number, win: Win, room: HTMLElement) {
  const v = gui.views[id]
  if (!v) return
  const r = rectOf(win), e = edge(), z = mag()
  const W = win.fixed ? v.w : Math.floor(room.offsetWidth / z), H = win.fixed ? v.h : Math.floor(room.offsetHeight / z)
  known.set(id, `${W} ${H}`)
  send('place', { ID: id, X: Math.round((r.x + e.x) / z), Y: Math.round((r.y + e.y) / z), W, H, Max: win.max })
}

async function draw(data: ArrayBuffer) {
  try {
    const n = new DataView(data).getUint32(0, true)
    const head: { id: number; w: number; h: number; parts: { x: number; y: number; w: number; h: number; n: number; t: string }[] } = JSON.parse(new TextDecoder().decode(new Uint8Array(data, 4, n)))
    let at = 4 + n
    const pictures = await Promise.all(head.parts.map((p) => createImageBitmap(new Blob([new Uint8Array(data, (at += p.n) - p.n, p.n)], { type: p.t }))))
    if (!gui.views[head.id]) return
    const c = canvasOf(head.id), g = c.getContext('2d')!
    if (c.width !== head.w || c.height !== head.h) {
      const old = c.width > 1 ? await createImageBitmap(c) : null
      Object.assign(c, { width: head.w, height: head.h })
      if (old) g.drawImage(old, 0, 0)
      measure(c)
    }
    head.parts.forEach((p, i) => g.drawImage(pictures[i]!, p.x, p.y))
  } finally {
    send('ack')
  }
}
/** The size on the page. */
export function measure(c: HTMLCanvasElement) {
  c.style.width = `${c.width * mag()}px`
  c.style.height = `${c.height * mag()}px`
}

function cursor(m: { text?: string; data?: string; hx?: number; hy?: number }) {
  const name = pointerName(m.text ?? '')
  if (name && CSS.supports('cursor', name)) return void (gui.cursor = name)
  if (!m.data) return void (gui.cursor = 'none')
  const img = new Image()
  img.onload = () => {
    const k = Math.max(1, Math.round((Math.max(1, Math.floor(scale.u + 0.4))) / devicePixelRatio))
    const c = Object.assign(document.createElement('canvas'), { width: img.width * k, height: img.height * k }), g = c.getContext('2d')!
    g.imageSmoothingEnabled = false
    g.drawImage(img, 0, 0, c.width, c.height)
    gui.cursor = `url(${c.toDataURL()}) ${(m.hx ?? 0) * k} ${(m.hy ?? 0) * k}, default`
  }
  img.src = m.data
}

// --- the clipboard

let later = ''
export function copy(text: string) {
  later = text
  give()
}
/** Browsers only allow this right after a key or a click, so it is tried again with the next one. */
export function give() {
  if (!later || !document.hasFocus()) return
  const text = later
  later = ''
  const old = () => {
    const before = document.activeElement as HTMLElement | null
    const box = Object.assign(document.createElement('textarea'), { value: text })
    box.style.cssText = 'position:fixed;opacity:0'
    document.body.append(box)
    box.select()
    if (!document.execCommand('copy')) later ||= text
    box.remove()
    before?.focus({ preventScroll: true })
  }
  if (navigator.clipboard?.writeText) navigator.clipboard.writeText(text).catch(old)
  else old()
}

// --- setting it up

let asking = false
/** Offers to install what is missing, which can be just the sound. Resolves to true once it is there. */
export async function install(sound = false): Promise<boolean> {
  if (asking) return false
  asking = true
  try {
    if (!(await confirm(sound ? t`To play the sound of graphical programs in this browser, the Viewer needs the package pulseaudio. Install it now?` : t`To show graphical programs from the server on this desktop, the Viewer needs the packages xvfb (a screen that only exists in memory) and pulseaudio (for sound). Install them now?`, t`Viewer`, t`Install`))) return false
    return await follow(await post<JobView>('/tools/viewer'))
  } catch (e) {
    showError(e, t`Viewer`)
    return false
  } finally {
    asking = false
  }
}

/** Runs something that opens windows, and offers the installation if that is what's missing. */
export async function run(path: string, body: unknown, name: string): Promise<boolean> {
  for (;;) {
    try {
      await post(path, body)
      return true
    } catch (e) {
      if ((e as { status?: number }).status !== 424) return showError(e, name), false
      if (!(await install())) return false
    }
  }
}
