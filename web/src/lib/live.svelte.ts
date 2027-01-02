// The connection of an open desktop (internal/server/live.go). It keeps the windows on the server, so that they are there
// again when this browser comes back, and brings what happens there: changes in folders, what others write in the same
// text, and questions before the server goes away.
import { api, ticket } from './api'
import { session } from './session.svelte'
import { reload, restored, type Desk } from './reload'
import { reopen, snapshot, wm } from './windows/wm.svelte'

/** A question to this admin: may everything be stopped? */
export interface Asked { id: string; what: '' | 'update' | 'reboot' | 'poweroff'; by: string; until: number }
/** How far this page is with asking the others. */
export interface Asking { id: string; waiting: string[]; refused: string; ok: boolean; until: number }
interface Hello { page: string; session: string; rev: number; state: Desk | null; keep: boolean; build: string }
type Message = { t: string } & Record<string, any>

export const live = $state({
  /** The session on the server, and this page in it. */
  session: '', page: '', on: false,
  /** Windows stay when the browser is closed. */
  keep: false,
  asked: [] as Asked[], asking: null as Asking | null,
  /** Another admin installs this version. */
  updating: null as { version: string; by: string } | null,
})

/** Texts in Notepad, by the name that the server calls them by. */
export const texts = new Map<string, { hear: (m: any) => void; join: () => void; lost: () => void; id: string }>()

const MIRROR = 's95-desk', MACHINE = 's95-machine', BUILD = 's95-build'
interface Mirror { session: string; rev: number; desk: Desk }

const random = () => Array.from(crypto.getRandomValues(new Uint8Array(12)), (x) => x.toString(16).padStart(2, '0')).join('')
/** This browser. Where nothing is kept, such as in private windows, it is a new one each time. */
function machine(): string {
  const id = localStorage.getItem(MACHINE) ?? random()
  localStorage.setItem(MACHINE, id)
  return id
}
function called(): string {
  const a = navigator.userAgent, has = (...list: [RegExp, string][]) => list.find(([x]) => x.test(a))?.[1]
  const browser = has([/Edg/, 'Edge'], [/OPR/, 'Opera'], [/Firefox|FxiOS/, 'Firefox'], [/Chrome|CriOS/, 'Chrome'], [/Safari/, 'Safari']) ?? 'Browser'
  const system = navigator.maxTouchPoints > 1 && /Mac/.test(a) ? 'iPad' : has([/iPhone/, 'iPhone'], [/Android/, 'Android'], [/Windows/, 'Windows'], [/Mac/, 'macOS'], [/CrOS/, 'ChromeOS'], [/Linux/, 'Linux'])
  return system ? `${browser} (${system})` : browser
}

let tab = random()
let ws: WebSocket | undefined
let running = false
let greeted = false // the windows from before are back
let timer: ReturnType<typeof setTimeout> | undefined
let wait = 500
let rev = 0
let said = '' // the windows as they were last kept
let own: Desk | null = null // from before the page loaded itself again
let old = false // the server has another version than this page
let passed = false // another tab writes the copy in this browser now

export function send(m: Message) {
  if (ws?.readyState === WebSocket.OPEN) ws.send(JSON.stringify(m))
}

// --- the windows

/** What only this page knows is lost when it is closed: something is being uploaded, or there is too much to keep. */
export const busy = { uploads: 0, full: false }
const unload = (e: BeforeUnloadEvent) => {
  keep()
  if (busy.uploads || busy.full) e.preventDefault()
}

/** Terminals and texts in windows, which go on while nobody looks. */
const held = (desk: Desk) => ({
  shells: desk.windows.map((w) => w.props.shell).filter((x): x is string => !!x),
  docs: desk.windows.map((w) => w.props.id).filter((x, i): x is string => desk.windows[i]!.app === 'notepad' && !!x),
})

/** Keeps the windows if something about them changed. */
function keep(always = false) {
  if (!greeted || !running) return
  const desk = snapshot(), now = JSON.stringify(desk)
  if (now === said && !always) return
  if (now !== said) rev++
  said = now
  // Also here: this is there at once, and has what the server didn't hear of any more.
  if (live.keep && !passed) {
    try {
      localStorage.setItem(MIRROR, JSON.stringify({ session: live.session, rev, desk } satisfies Mirror))
    } catch {
      localStorage.removeItem(MIRROR)
    }
  }
  send({ t: 'desk', rev, state: desk, ...held(desk), empty: !desk.windows.length })
}

function mirrored(h: Hello): Mirror | null {
  try {
    const m = JSON.parse(localStorage.getItem(MIRROR) ?? 'null') as Mirror | null
    return m && m.session === h.session && m.rev > h.rev ? m : null
  } catch {
    return null
  }
}

let ready = () => {}
function greet(h: Hello) {
  Object.assign(live, { session: h.session, page: h.page, on: true, keep: h.keep })
  wait = 500
  if (!greeted) {
    const mirror = mirrored(h)
    rev = Math.max(h.rev, mirror?.rev ?? 0)
    const desk = own ?? mirror?.desk ?? h.state
    if (desk?.windows) reopen(desk)
    greeted = true
    ready()
  }
  passed = false
  old = !!h.build && h.build !== __BUILD__ && sessionStorage.getItem(BUILD) !== h.build
  if (old) sessionStorage.setItem(BUILD, h.build) // once, in case something in between keeps an old copy
  for (const x of [...texts.values()]) x.join()
  follow()
  keep(true)
  renew()
}

/** After an update, a page that is still open loads the new version. */
function renew() {
  if (!old || session.leaving === 'update' || busy.uploads) return // lib/power.ts does it then
  old = false
  reload()
}

/** Starts the connection and shows the windows from before. Resolves when they are there. */
export function start(): { ready: Promise<void>; stop: () => void } {
  running = true
  greeted = false
  said = ''
  own = restored()
  const there = new Promise<void>((done) => (ready = done))
  void connect(false)
  const every = setInterval(() => (keep(), renew()), 1000), hide = () => document.hidden && keep()
  document.addEventListener('visibilitychange', hide)
  addEventListener('beforeunload', unload)
  addEventListener('pagehide', hidden)
  addEventListener('online', again)
  addEventListener('storage', other)
  return {
    ready: there,
    stop: () => {
      keep()
      stop()
      clearInterval(every)
      document.removeEventListener('visibilitychange', hide)
      removeEventListener('beforeunload', unload)
      removeEventListener('pagehide', hidden)
      removeEventListener('online', again)
      removeEventListener('storage', other)
      Object.assign(wm, { windows: [], tree: null }) // another user may log in
    },
  }
}
const hidden = () => keep()
const other = (e: StorageEvent) => e.key === MIRROR && !live.on && (passed = true)
function stop() {
  running = false
  clearTimeout(timer)
  ws?.close()
  ws = undefined
  Object.assign(live, { on: false, session: '', page: '', asked: [], asking: null, updating: null })
}
/** Closes the connection without keeping anything, as the session is over. */
export function forget() {
  greeted = false
  localStorage.removeItem(MIRROR)
  stop()
}

const again = () => running && !live.on && (clearTimeout(timer), void connect(true))
async function connect(back: boolean) {
  const later = () => {
    if (!running) return
    clearTimeout(timer)
    timer = setTimeout(connect, wait, back || greeted)
    wait = Math.min(wait * 1.6, 8000)
  }
  let pass: string
  try {
    pass = await ticket()
  } catch {
    return later() // without a login, the page shows that, and stops this
  }
  if (!running || (ws && ws.readyState < WebSocket.CLOSING)) return
  const q = new URLSearchParams({ ticket: pass, machine: machine(), tab, name: called(), ...(back && greeted && { again: '1' }) })
  const sock = (ws = new WebSocket(`${location.protocol === 'https:' ? 'wss' : 'ws'}://${location.host}/api/live?${q}`))
  sock.onmessage = (e) => ws === sock && hear(JSON.parse(e.data))
  sock.onclose = () => {
    if (ws !== sock) return
    ws = undefined
    if (!running) return
    live.on = false
    for (const x of [...texts.values()]) x.lost()
    later()
  }
}

function hear(m: Message) {
  switch (m.t) {
    case 'hello': return greet(m as unknown as Hello)
    case 'dir': return void watched.get(m.path)?.forEach((fn) => fn())
    case 'doc': return texts.get(m.to)?.hear(m)
    case 'taken': {
      // Another tab of this browser goes on with the windows.
      for (const x of [...texts.values()]) x.lost()
      if (live.on) keep(true) // otherwise that tab is already further than this one
      send({ t: 'bye' })
      const sock = ws
      ws = undefined // closing it now could lose the above
      setTimeout(() => sock?.close(), 2000)
      greeted = false
      session.elsewhere = true
      return
    }
    case 'out': {
      greeted = false
      session.loggedIn = false
      return
    }
    case 'unkept': return void (busy.full = true)
    case 'asked': {
      live.asked = live.asked.filter((x) => x.id !== m.id)
      if (m.what) live.asked.push({ ...(m as unknown as Asked), until: Date.now() + m.until })
      return
    }
    case 'asking': return void (live.asking = { ...(m as unknown as Asking), until: Date.now() + m.until })
    case 'updating': return void (live.updating = m.version ? { version: m.version, by: m.by } : null)
  }
}

// --- folders

const watched = new Map<string, Set<() => void>>()
let pending = 0
function follow() {
  pending = 0
  send({ t: 'dirs', dirs: [...watched.keys()] })
}
/** Calls fn when something in a folder changes, for as long as it is shown. */
export function watchDir(path: string, fn: () => void): () => void {
  const list = watched.get(path) ?? new Set()
  watched.set(path, list.add(fn))
  pending ||= window.setTimeout(follow, 50)
  return () => {
    list.delete(fn)
    if (!list.size && watched.get(path) === list) watched.delete(path)
    pending ||= window.setTimeout(follow, 50)
  }
}

// --- terminals

export const newShell = () => random()
/** Ends a terminal whose window was closed. */
export const endShell = (shell: string) => live.session && void api('DELETE', `/sessions/${live.session}/terminals/${shell}`).catch(() => {})
export const tabOf = () => tab
export const useTab = (id: string) => (tab = id)
