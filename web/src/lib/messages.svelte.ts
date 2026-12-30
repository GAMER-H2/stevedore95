// Messages: what everyone writes to each other. This keeps the channels up to date, for the window and for the icon in
// the taskbar, and tells the user about new messages.
import { get, q } from './api'
import { t, tr } from './i18n'
import { session } from './session.svelte'
import { play } from './sounds.svelte'
import { server } from './state.svelte'
import type { AgentID } from './types'
import { openOnce, wm } from './windows/wm.svelte'

export interface Said {
  n: number; channel: string; by?: string; name?: string; agent?: { kind: AgentID; model: string; for: string }; text?: string; image?: string; thread?: number; pinned?: boolean; failed?: boolean
  mentions?: { name: string; user?: string; agent?: AgentID }[]; asked?: { tool: string; text: string; reason?: string; state: 'ask' | 'allowed' | 'refused' }
  /** A conversation in Agents. */
  opened?: string; time: string; deleted?: boolean; replies?: number
}
export interface Channel { name: string; by: string; unread: number; /** Those to tell the user about. */ news: number }
export interface Working { id: string; channel: string; thread: number; agent: NonNullable<Said['agent']> }
export interface View { rev: number; reset: boolean; people: number; channels: Channel[]; working: Working[]; messages: Said[]; news: Said[] }
export interface Person { id: string; name: string; colour: string; picture: string }
export interface Page { first: Said | null; messages: Said[]; more: boolean; pinned: Said[]; threads: (Said & { unread: boolean })[] }

export const chat = $state({ rev: 0, channels: [] as Channel[], working: [] as Working[], people: [] as Person[], agents: [] as { name: string; kind: AgentID; model: string }[], balloon: null as Said | null })
export const news = () => chat.channels.reduce((n, c) => n + c.news, 0)
/** Whether the taskbar shows the icon. */
export const tray = () => !server.settings?.messagesOff

const files = import.meta.glob<string>('../apps/messages/emojis/*.gif', { eager: true, query: '?url', import: 'default' })
export const emojis = new Map(Object.entries(files).map(([path, url]) => [path.replace(/^.*\/|\.gif$/g, ''), url]))

// Orange, green and purple belong to the agents.
export const agentColours: Record<AgentID, string> = { claude: '#c85a00', codex: '#008000', local: '#800080' }
export const nameColours = ['#000080', '#0000ff', '#008080', '#800000', '#c00000', '#808000', '#c71585', '#606060', '#000000']
/** The one a user has who didn't choose any. */
export const usualColour = (id: string) => {
  const i = chat.people.findIndex((p) => p.id === id)
  return nameColours[(i < 0 ? 7 : i) % 8]!
}
export const person = (id?: string) => chat.people.find((p) => p.id === id)
export const authorOf = (m: Said) => (m.agent ? m.agent.model || m.agent.kind : (person(m.by)?.name ?? m.name ?? ''))
export const colourOf = (m: Said) => (m.agent ? agentColours[m.agent.kind] : person(m.by)?.colour || usualColour(m.by ?? ''))
/** A message in one line, without its Markdown. */
export const short = (m: Said) => (m.asked ? t`May I do this?` + ' ' + m.asked.text : m.failed ? tr(m.text!) : m.text?.replace(/!?\[([^\]]*)\]\([^)]*\)/g, '$1').replace(/[*`~#>]+/g, '').replace(/\s+/g, ' ').trim()) || t`Picture`

let known = 0
export async function loadPeople() {
  Object.assign(chat, await get<Pick<typeof chat, 'people' | 'agents'>>('/messages/people'))
}
/** What wants to know of changes: the open windows. */
const listeners = new Set<(v: View) => void>()
export function listen(fn: (v: View) => void) {
  listeners.add(fn)
  if (known) loadPeople().catch(() => {}) // agents may have been set up since
  return () => void listeners.delete(fn)
}

const told = new Set<string>()
let hiding = 0
function tell(list: Said[]) {
  const fresh = list.filter((m) => !told.has(m.channel + m.time) && told.add(m.channel + m.time))
  const w = wm.windows.find((w) => w.app === 'messages')
  const seen = (m: Said) => w && !w.min && wm.active === w.id && !document.hidden && (w.props.channel || 'general') === m.channel && (w.props.thread || 0) === (m.thread ?? 0)
  const m = fresh.filter((m) => !seen(m)).at(-1)
  if (!m || !tray()) return
  play('message')
  chat.balloon = m
  clearTimeout(hiding)
  hiding = window.setTimeout(() => (chat.balloon = null), 8000)
  if (!pushing() || (!document.hidden && document.hasFocus())) return
  const n = new Notification(t`${authorOf(m)} in #${m.channel}`, { body: short(m), tag: 's95-messages', icon: '/icon-180.png' })
  n.onclick = () => (window.focus(), n.close(), show(m))
}

export function show(m: Pick<Said, 'channel' | 'thread' | 'n'>) {
  chat.balloon = null
  Object.assign(openOnce('messages').props, { channel: m.channel, thread: m.thread ?? 0, at: m.n })
}

/** Browsers allow notifications on HTTPS pages only. */
export const canPush = () => 'Notification' in window && isSecureContext
/** Of several tabs, one shows the notifications: the one that has the lock. */
let first = false
const pushing = () => first && tray() && !!server.settings?.messagesPush && canPush() && Notification.permission === 'granted'

async function sync(wait: boolean) {
  const v = await get<View>(`/messages?since=${chat.rev}&wait=${wait ? 1 : 0}`)
  const start = !chat.rev
  chat.rev = v.rev
  chat.channels = v.channels
  chat.working = v.working
  if (chat.balloon && !v.channels.some((c) => c.name === chat.balloon!.channel && c.news)) chat.balloon = null // read meanwhile
  if (known !== v.people) {
    known = v.people
    await loadPeople().catch(() => {})
  }
  for (const fn of listeners) fn(v)
  if (!start) tell(v.news)
}
/** Runs as long as the desktop is there. The server is only asked if something happened, or to wait for that. */
export function follow() {
  let over = false, asked = false, free = () => {}
  const rest = (ms: number) => new Promise((r) => setTimeout(r, ms))
  ;(async () => {
    await null // so that the effect that calls this doesn't run again when something below changes
    while (!over) {
      if (server.settings?.messagesPush && canPush() && !asked) {
        asked = true
        void navigator.locks.request('s95-messages', () => new Promise<void>((done) => {
          free = () => ((first = false), done())
          if (over) done()
          else first = true
        }))
      }
      const live = pushing() || (listeners.size > 0 && !document.hidden)
      if (!live && (document.hidden || (!tray() && !listeners.size) || (chat.rev && (server.stats?.messages ?? 0) <= chat.rev))) {
        await rest(500)
        continue
      }
      await sync(live && chat.rev > 0).catch(() => rest(3000))
    }
  })()
  return () => {
    over = true
    free()
    Object.assign(chat, { rev: 0, channels: [], working: [], balloon: null })
    known = 0
  }
}

const pictures = new Map<string, Promise<string>>()
export function picture(name: string): Promise<string> {
  let p = pictures.get(name)
  if (!p) {
    p = get<{ data: string }>('/messages/pictures/' + q(name)).then((r) => r.data)
    p.catch(() => pictures.delete(name))
    pictures.set(name, p)
  }
  return p
}
const read = (b: Blob) => new Promise<string>((done, fail) => {
  const r = new FileReader()
  r.onload = () => done(String(r.result))
  r.onerror = () => fail(r.error)
  r.readAsDataURL(b)
})
/** Makes a picture small before it is sent. GIFs go as they are, because they may move. Resolves to a data: address. */
export async function prepare(file: Blob): Promise<string> {
  if (file.type === 'image/gif') {
    if (file.size > 5 * 2 ** 20) throw new Error(t`A GIF can have up to 5 MB.`)
    return read(file)
  }
  const img = new Image(), url = URL.createObjectURL(file)
  try {
    img.src = url
    await img.decode()
    const by = Math.min(1, 128 / Math.max(img.naturalWidth, img.naturalHeight))
    const canvas = Object.assign(document.createElement('canvas'), { width: Math.max(1, Math.round(img.naturalWidth * by)), height: Math.max(1, Math.round(img.naturalHeight * by)) })
    canvas.getContext('2d')!.drawImage(img, 0, 0, canvas.width, canvas.height)
    return canvas.toDataURL('image/png')
  } catch {
    throw new Error(t`This picture can't be used.`)
  } finally {
    URL.revokeObjectURL(url)
  }
}
export const mine = (m: { agent?: Said['agent']; by?: string }) => (m.agent ? m.agent.for : m.by) === session.user?.id
