// The part of the editor that several people write in at once. The server decides the order of the changes
// (internal/docs); this sends what was typed here, and fits what others typed into it.
import { collab, getSyncedVersion, receiveUpdates, sendableUpdates } from '@codemirror/collab'
import { ChangeSet, EditorState, StateEffect, StateField, Text, type Extension } from '@codemirror/state'
import { Decoration, EditorView, WidgetType, type DecorationSet } from '@codemirror/view'
import type { SharedText, Someone, TextMessage } from '../lib/texts.svelte'

/** What changed between two texts: what is the same at the start and the end stays. */
export function difference(from: Text, to: Text): ChangeSet {
  const a = from.toString(), b = to.toString(), short = Math.min(a.length, b.length)
  const half = (s: string, i: number) => i > 0 && i < s.length && s.charCodeAt(i) >= 0xdc00 && s.charCodeAt(i) < 0xe000 && s.charCodeAt(i - 1) >= 0xd800 && s.charCodeAt(i - 1) < 0xdc00
  let i = 0, j = 0
  while (i < short && a.charCodeAt(i) === b.charCodeAt(i)) i++
  if (half(a, i) || half(b, i)) i--
  while (j < short - i && a.charCodeAt(a.length - 1 - j) === b.charCodeAt(b.length - 1 - j)) j++
  if (half(a, a.length - j) || half(b, b.length - j)) j--
  return ChangeSet.of(i === a.length && i === b.length ? [] : { from: i, to: a.length - j, insert: to.slice(i, b.length - j) }, a.length)
}

// --- the cursors of the others

interface Place { from: number; to: number; who: Someone; moved: number }
const places = StateEffect.define<Map<string, Place>>()

class Cursor extends WidgetType {
  constructor(readonly who: Someone, readonly moved: number) { super() }
  eq(o: Cursor) { return o.who.id === this.who.id && o.who.colour === this.who.colour && o.who.name === this.who.name && o.moved === this.moved }
  toDOM() {
    const el = document.createElement('span'), name = document.createElement('span')
    el.className = 'cm-other'
    el.style.setProperty('--who', this.who.colour)
    name.className = 'cm-who'
    name.textContent = this.who.name
    el.append('\u2060', name, '\u2060') // so that it has the height of the line
    return el
  }
  ignoreEvent() { return true }
}
const others = StateField.define<{ map: Map<string, Place>; deco: DecorationSet }>({
  create: () => ({ map: new Map(), deco: Decoration.none }),
  update(v, tr) {
    let map = v.map
    if (tr.docChanged && map.size) map = new Map([...map].map(([id, p]) => [id, { ...p, from: tr.changes.mapPos(p.from, 1), to: tr.changes.mapPos(p.to, 1) }]))
    for (const e of tr.effects) if (e.is(places)) map = e.value
    if (map === v.map) return v
    const n = tr.state.doc.length, list = [...map.values()].flatMap((p) => {
      const at = Math.min(p.to, n), a = Math.min(p.from, p.to, n), b = Math.min(Math.max(p.from, p.to), n)
      return [
        ...(a < b ? [Decoration.mark({ class: 'cm-chosen', attributes: { style: `--who: ${p.who.colour}` } }).range(a, b)] : []),
        Decoration.widget({ widget: new Cursor(p.who, p.moved), side: 1 }).range(at),
      ]
    })
    return { map, deco: Decoration.set(list, true) }
  },
  provide: (f) => EditorView.decorations.from(f, (v) => v.deco),
})

/** Connects an editor to its text. */
export class Sync {
  private view: EditorView | null = null
  /** The text as the server has it, without what is still on its way there. */
  private base: Text
  /** How far the versions of the server are from those counted here. */
  private offset: number
  private sending = false
  private told = ''
  private timer: ReturnType<typeof setTimeout> | undefined

  constructor(private text: SharedText) {
    const s = text.start!
    this.base = Text.of(s.lines)
    this.offset = s.unsent?.version ?? s.reply.version
  }
  get doc() { return this.base }
  get extension(): Extension {
    return [
      collab({ startVersion: 0, clientID: 'me' }), others, EditorState.allowMultipleSelections.of(false),
      EditorView.updateListener.of((u) => {
        if (u.docChanged) this.note()
        if (u.docChanged) this.push()
        else if (u.selectionSet) this.point()
      }),
    ]
  }
  attach(view: EditorView) {
    this.view = view
    const { unsent, reply } = this.text.start!
    if (unsent) view.dispatch({ changes: difference(this.base, Text.of(unsent.text)) })
    this.text.unsent = () => this.unsent()
    this.hear(reply)
    this.text.listen((m) => this.hear(m))
    return () => {
      this.view = null
      clearTimeout(this.timer)
    }
  }
  private note() {
    this.text.version = getSyncedVersion(this.view!.state) + this.offset
    this.text.ahead = !!sendableUpdates(this.view!.state).length
  }
  private unsent() {
    if (!this.view || !this.text.ahead) return undefined
    return { base: this.base.toJSON(), text: this.view.state.doc.toJSON(), epoch: this.text.epoch, version: this.text.version, ids: [...this.text.ids] }
  }

  // --- to the server

  private push() {
    const v = this.view
    if (!v || this.sending || !this.text.on) return
    const list = sendableUpdates(v.state)
    if (!list.length) return
    this.sending = true
    const { anchor, head } = v.state.selection.main
    this.text.say('push', { version: getSyncedVersion(v.state) + this.offset, changes: list.map((u) => u.changes.toJSON()), from: anchor, cursor: head })
  }
  private point() {
    this.timer ??= setTimeout(() => {
      this.timer = undefined
      const v = this.view
      if (!v || !this.text.on || this.text.ahead) return // with the text, it goes along
      const { anchor, head } = v.state.selection.main, now = `${anchor} ${head}`
      if (now === this.told) return
      this.told = now
      this.text.say('cursor', { version: getSyncedVersion(v.state) + this.offset, from: anchor, cursor: head })
    }, 80)
  }

  // --- from the server

  private take(version: number, list: { clientID: string; changes: any }[]) {
    const v = this.view!, have = getSyncedVersion(v.state) + this.offset
    const news = list.slice(Math.max(0, have - version)).map((u) => ({ clientID: this.text.ids.includes(u.clientID) ? 'me' : u.clientID, changes: ChangeSet.fromJSON(u.changes) }))
    for (const u of news) this.base = u.changes.apply(this.base)
    if (news.length) v.dispatch(receiveUpdates(v.state, news))
  }
  /** The server has a text whose changes since ours aren't known. */
  private reset(m: TextMessage) {
    const v = this.view!, now = Text.of(m.lines!)
    const mine = sendableUpdates(v.state)
    if (mine.length && now.eq(v.state.doc)) v.dispatch(receiveUpdates(v.state, mine.map((u) => ({ clientID: 'me', changes: u.changes })))) // all of it did arrive
    else if (!now.eq(this.base)) v.dispatch(receiveUpdates(v.state, [{ clientID: 'server', changes: difference(this.base, now) }]))
    this.base = now
    this.offset = m.version - getSyncedVersion(v.state)
  }
  private hear(m: TextMessage) {
    const v = this.view
    if (!v) return
    try {
      switch (m.op) {
        case 'open': {
          this.sending = false
          if (m.lines) this.reset(m)
          else this.take(m.version - (m.updates?.length ?? 0), m.updates ?? [])
          this.text.epoch = m.epoch!
          this.told = ''
          this.point()
          break
        }
        case 'more': {
          if (m.version > getSyncedVersion(v.state) + this.offset) return this.text.join() // something is missing
          this.take(m.version, m.updates ?? [])
          if (this.text.ids.includes(m.by ?? '')) this.sending = false
          break
        }
        case 'behind': this.sending = false; break
        case 'failed': if (m.what === 'push') return this.text.again()
      }
    } catch (e) {
      console.error(e)
      return this.text.again() // rather than two different texts
    }
    this.note()
    this.show(m)
    this.push()
  }

  /** Shows where the others are. Places are for the text of the server, without what was typed here since. */
  private show(m: TextMessage) {
    const v = this.view!, old = v.state.field(others).map, now = new Map<string, Place>(), mine = sendableUpdates(v.state)
    const here = (pos: number) => mine.reduce((p, u) => (p <= u.changes.length ? u.changes.mapPos(p, 1) : p), pos)
    for (const who of this.text.others) {
      if (who.away) continue
      const was = old.get(who.id)
      if (m.by === who.id && (m.op === 'more' || m.op === 'cursor')) now.set(who.id, { who, from: here(m.from), to: here(m.cursor), moved: (was?.moved ?? 0) + 1 })
      else if (was && !m.people) now.set(who.id, { ...was, who })
      else now.set(who.id, { who, from: here(who.from), to: here(who.to), moved: was?.moved ?? 0 })
    }
    if (now.size || old.size) v.dispatch({ effects: places.of(now) })
  }
}
