// A text in Notepad that several people can have open at once (internal/docs). This is the side of the window: what the
// text is called, who else is there, saving. Its changes go through ui/shared.ts, which comes with the editor.
import { live, send, texts } from './live.svelte'
import { tr } from './i18n'
import { usualColour } from './messages.svelte'

export interface Someone { id: string; user: string; name: string; colour: string; away: boolean; write: boolean; from: number; to: number }
export interface TextMessage {
  op: 'open' | 'more' | 'behind' | 'cursor' | 'saved' | 'state' | 'people' | 'closed' | 'failed'
  id: string; version: number; epoch?: string; lines?: string[]; windows?: boolean; updates?: { clientID: string; changes: any }[]
  path?: string; encoding?: string; dirty?: boolean; conflict?: boolean; gone?: boolean
  people?: Someone[]; by?: string; from: number; cursor: number; what?: string; error?: string
}
/** What was typed and didn't reach the server yet, with the text that it was typed into. */
export interface Unsent { base: string[]; text: string[]; epoch: string; version: number; ids: string[] }
/** What the editor starts with. */
export interface Start { lines: string[]; windows: boolean; unsent?: Unsent; reply: TextMessage }

let count = 0

export class SharedText {
  path = $state('')
  encoding = $state('')
  /** Not saved yet, by anybody. */
  dirty = $state(false)
  /** The file was changed by another program, and so was the text. */
  conflict = $state(false)
  gone = $state(false)
  people = $state<Someone[]>([])
  write = $state(true)
  /** The connection is there. */
  on = $state(false)
  error = $state('')
  /** Typed here, but not on the server yet. */
  ahead = $state(false)
  start = $state.raw<Start | null>(null)
  id: string
  epoch = ''
  version = 0
  /** What the server called this window since the text was opened. */
  ids: string[] = []
  /** The editor takes the messages once it is there. */
  sink: ((m: TextMessage) => void) | null = null
  unsent: (() => Unsent | undefined) | null = null
  private early: TextMessage[] = []
  private waiting: { op: string; done: (error: string | null) => void }[] = []
  private ref = `n${++count}`
  private before?: Unsent
  private first: string

  constructor(o: { id?: string; path?: string; text?: string; unsent?: Unsent }) {
    this.id = o.id ?? ''
    this.path = o.path ?? ''
    this.first = o.text ?? ''
    this.before = o.unsent
    if (o.unsent) Object.assign(this, { epoch: o.unsent.epoch, version: o.unsent.version, ids: o.unsent.ids })
    this.join()
  }
  private key = ''
  private register() {
    texts.delete(this.key)
    this.key = `${live.page}.${this.ref}`
    texts.set(this.key, this)
    this.ids.push(this.key)
  }

  /** Opens the text, also again after the connection was lost. */
  join() {
    texts.delete(this.key)
    texts.set((this.key = this.ref), this) // until there is a connection
    if (!live.on) return
    this.register()
    this.say('open', { path: this.path, epoch: this.epoch, version: this.version, text: this.first })
  }
  lost() {
    this.on = false
    this.settle('', null)
  }
  say(op: string, more: Record<string, unknown> = {}) {
    send({ t: 'doc', op, ref: this.ref, id: this.id, ...more })
  }
  /** Gives up what couldn't be sent, and takes what the server has. */
  again() {
    this.start = null
    this.sink = null
    this.before = undefined
    this.epoch = ''
    this.ahead = false
    this.join()
  }

  hear(m: TextMessage) {
    if (m.path !== undefined) Object.assign(this, { path: m.path, encoding: m.encoding, dirty: m.dirty, conflict: m.conflict, gone: m.gone })
    if (m.people) {
      this.people = m.people.map((p) => ({ ...p, colour: p.colour || usualColour(p.user) }))
      this.write = m.people.find((p) => p.id === this.key)?.write ?? true
    }
    switch (m.op) {
      case 'open':
        Object.assign(this, { on: true, error: '', id: m.id })
        if (!this.start) {
          const b = this.before
          this.start = { lines: b?.base ?? m.lines ?? [''], windows: !!m.windows, unsent: b, reply: m }
          this.early = []
          return
        }
        break
      case 'more':
      case 'state': // these have no answer of their own
        this.settle('load', null)
        this.settle('mine', null)
        break
      case 'saved': this.settle('save', null, m.by); break
      case 'closed':
        Object.assign(this, { on: false, write: false, error: tr(m.error ?? '') })
        texts.delete(this.key)
        return
      case 'failed':
        if (m.what === 'open') this.error = tr(m.error ?? '')
        else this.settle(m.what ?? '', tr(m.error ?? ''))
        break
    }
    if (this.sink) this.sink(m)
    else this.early.push(m)
  }
  /** For the editor: everything that came so far, and from now on. */
  listen(fn: (m: TextMessage) => void) {
    this.sink = fn
    for (const m of this.early.splice(0)) fn(m)
  }

  private settle(op: string, error: string | null, by?: string) {
    const mine = this.waiting.filter((w) => !op || (w.op === op && (by === undefined || by === this.key)))
    this.waiting = this.waiting.filter((w) => !mine.includes(w))
    for (const w of mine) w.done(op ? error : 'lost')
  }
  /** Asks for something. Resolves to what went wrong, 'lost' without a connection, or null. */
  do(op: 'save' | 'load' | 'mine', more: Record<string, unknown> = {}): Promise<string | null> {
    if (!this.on) return Promise.resolve('lost')
    this.say(op, more)
    return new Promise((done) => void this.waiting.push({ op, done }))
  }

  /** Closes it here. Without others, it is only kept until this. */
  leave() {
    this.say('leave')
    this.stop()
  }
  stop() {
    texts.delete(this.key)
    this.sink = null
  }
  get others() {
    return this.people.filter((p) => p.id !== this.key)
  }
}
