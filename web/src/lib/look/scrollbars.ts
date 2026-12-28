// The scroll bars of the desktop. Browsers only partly allow styling their own (Firefox: just the colours), so those
// are hidden and drawn here. Scrolling itself stays the browser's: these bars only show the position and change it.
import { d } from './scale.svelte'

export interface Range { /** Where it is now. */ at: number; /** The part that can be seen. */ view: number; /** Everything. */ all: number }

/** One bar. `range` says what to show, `go` scrolls to a position, `step` is one click on an arrow. */
export class Bar {
  readonly el = document.createElement('div')
  private track = document.createElement('div')
  private thumb = document.createElement('div')
  private room = 0
  private length = 0

  constructor(private tall: boolean, private range: () => Range, private go: (to: number) => void, private step: () => number) {
    this.el.className = tall ? 'sb tall' : 'sb wide'
    this.el.setAttribute('aria-hidden', 'true') // the keyboard scrolls the content itself
    this.track.className = 'sb-track'
    this.thumb.className = 'sb-thumb'
    this.track.append(this.thumb)
    this.el.append(this.arrow(-1), this.track, this.arrow(1))
    this.el.addEventListener('mousedown', (e) => e.preventDefault()) // keeps the focus where it is
    this.track.addEventListener('pointerdown', (e) => (e.target === this.thumb ? this.drag(e) : this.page(e)))
  }

  private arrow(way: 1 | -1) {
    const b = document.createElement('div')
    b.className = `sb-arrow ${way < 0 ? 'back' : 'on'}`
    b.addEventListener('pointerdown', (e) => this.hold(e, b, () => this.go(this.range().at + way * this.step())))
    return b
  }
  /** Repeats while the button is held. */
  private hold(e: PointerEvent, el: HTMLElement, act: () => void, moved = (_: PointerEvent) => {}) {
    if (e.button) return
    el.setPointerCapture(e.pointerId)
    el.classList.add('down')
    act()
    let timer = setTimeout(function again() {
      act()
      timer = setTimeout(again, 50)
    }, 300)
    this.until(el, moved, () => clearTimeout(timer))
  }
  private until(el: HTMLElement, move: (e: PointerEvent) => void, end = () => {}) {
    const stop = () => {
      el.classList.remove('down')
      el.removeEventListener('pointermove', move)
      end()
    }
    el.addEventListener('pointermove', move)
    el.addEventListener('lostpointercapture', stop, { once: true })
  }
  /** The place on the track, from 0 to 1. */
  private place(e: PointerEvent) {
    const r = this.track.getBoundingClientRect()
    return this.tall ? (e.clientY - r.top) / r.height : (e.clientX - r.left) / r.width
  }
  private page(e: PointerEvent) {
    let to = this.place(e)
    const way = Math.sign(to * this.room - this.start())
    this.hold(e, this.track, () => {
      const at = to * this.room, start = this.start()
      // Stops where the pointer is.
      if (way < 0 ? at >= start : at <= start + this.length) return
      const { at: now, view } = this.range()
      this.go(now + way * Math.max(view - this.step(), view / 2))
      this.update()
    }, (m) => (to = this.place(m)))
  }
  private drag(e: PointerEvent) {
    if (e.button) return
    this.thumb.setPointerCapture(e.pointerId)
    const from = this.place(e), was = this.range().at
    this.until(this.thumb, (m) => {
      const { all, view } = this.range(), free = this.room - this.length
      if (free > 0) this.go(was + (((this.place(m) - from) * this.room) / free) * (all - view))
    })
  }
  private start() {
    const { at, view, all } = this.range()
    return all > view ? Math.round((Math.max(0, Math.min(1, at / (all - view)))) * (this.room - this.length)) : 0
  }

  update() {
    const { view, all } = this.range(), off = all <= view
    this.room = this.tall ? this.track.clientHeight : this.track.clientWidth
    this.length = Math.max(d(12), Math.round((this.room * view) / all))
    this.el.classList.toggle('off', off)
    const hide = off || this.length >= this.room
    const s = this.thumb.style, px = `${this.length}px`, at = `${this.start()}px`
    s.display = hide ? 'none' : ''
    s[this.tall ? 'height' : 'width'] = px
    s[this.tall ? 'top' : 'left'] = at
  }
}

/** The bars around one element. They lie over it, in space that a border keeps free. */
class Bars {
  private frame = document.createElement('div')
  private corner = document.createElement('div')
  private x: Bar
  private y: Bar
  private seen = ''
  private right = 0
  private bottom = 0

  constructor(readonly el: HTMLElement) {
    this.frame.className = 'sb-frame'
    this.corner.className = 'sb-corner'
    const step = () => d(el.matches('textarea, .cm-scroller, pre') ? 14 * 3 : 40)
    this.x = new Bar(false, () => ({ at: el.scrollLeft, view: el.clientWidth, all: el.scrollWidth }), (to) => (el.scrollLeft = to), step)
    this.y = new Bar(true, () => ({ at: el.scrollTop, view: el.clientHeight, all: el.scrollHeight }), (to) => (el.scrollTop = to), step)
    // The bars are not inside the element, so the wheel would do nothing over them.
    this.frame.addEventListener('wheel', (e) => {
      const unit = e.deltaMode === 1 ? d(16) : e.deltaMode === 2 ? el.clientHeight : 1
      const sideways = (e.target as Element).closest('.wide') && !e.deltaX
      el.scrollBy(sideways ? e.deltaY * unit : e.deltaX * unit, sideways ? 0 : e.deltaY * unit)
      e.preventDefault()
    }, { passive: false })
  }

  private space(right: number, bottom: number) {
    if (right !== this.right) this.el.style.borderRight = right ? `${right}px solid transparent` : ''
    if (bottom !== this.bottom) this.el.style.borderBottom = bottom ? `${bottom}px solid transparent` : ''
    this.right = right
    this.bottom = bottom
  }
  private state = () => [this.el.offsetWidth, this.el.offsetHeight, this.el.scrollWidth, this.el.scrollHeight, d(16)].join()

  update() {
    const { el, frame } = this
    if (!el.offsetWidth) return
    const css = getComputedStyle(el), size = d(16)
    const can = (o: string) => o === 'auto' || o === 'scroll'
    if (this.state() !== this.seen) {
      // Text can fit without a bar and not with it, so this looks without one first.
      const top = el.scrollTop, left = el.scrollLeft
      if (el.scrollHeight < 2 * el.clientHeight) this.space(0, this.bottom && size)
      if (el.scrollWidth < 2 * el.clientWidth) this.space(this.right && size, 0)
      for (let i = 0; i < 3; i++) this.space(this.right || (can(css.overflowY) && el.scrollHeight > el.clientHeight) ? size : 0, this.bottom || (can(css.overflowX) && el.scrollWidth > el.clientWidth) ? size : 0)
      if (el.scrollTop !== top) el.scrollTop = top
      if (el.scrollLeft !== left) el.scrollLeft = left
      this.seen = this.state()
    }
    if (!this.right && !this.bottom) return this.remove()
    if (el.nextSibling !== frame) el.after(frame)
    // Inside something else that scrolls, the bars have to move along.
    for (let p = el.parentElement; p && p !== frame.offsetParent; p = p.parentElement) if (all.has(p)) {
      p.style.position = 'relative'
      break
    }
    const set = (e: HTMLElement, v: Record<string, string>) => {
      for (const [k, x] of Object.entries(v)) if (e.style.getPropertyValue(k) !== x) e.style.setProperty(k, x)
    }
    // A sunken edge goes around the bars as well.
    const edge = css.boxShadow === 'none' ? '0' : 'var(--edge)'
    set(frame, {
      left: `${el.offsetLeft}px`, top: `${el.offsetTop}px`, width: `${el.offsetWidth}px`, height: `${el.offsetHeight}px`,
      padding: edge, 'box-shadow': css.boxShadow, 'border-radius': css.borderRadius,
    })
    const show = (e: HTMLElement, on: boolean) => (on ? e.parentNode !== frame && frame.append(e) : e.remove())
    show(this.y.el, !!this.right)
    show(this.x.el, !!this.bottom)
    show(this.corner, !!this.right && !!this.bottom)
    this.scrolled()
  }
  scrolled() {
    if (this.right) this.y.update()
    if (this.bottom) this.x.update()
  }
  remove() {
    this.frame.remove()
  }
}

const all = new Map<Element, Bars>()
const KINDS = 'div, pre, textarea, nav, ul, form, section'

export function drawScrollbars(app: HTMLElement) {
  let planned = false
  const sizes = new ResizeObserver(() => update()) // before the browser draws, so that the bars never lag behind
  const plan = () => {
    if (!planned) requestAnimationFrame(update)
    planned = true
  }
  const watchSize = (el: Element) => {
    for (const c of el.children) sizes.observe(c, { box: 'border-box' })
  }
  function find(el: Element) {
    if (all.has(el) || !el.matches(KINDS) || el.closest('.sb-frame, .xterm')) return
    const s = getComputedStyle(el)
    if (!/auto|scroll/.test(s.overflowX + s.overflowY)) return
    all.set(el, new Bars(el as HTMLElement))
    sizes.observe(el, { box: 'border-box' })
    watchSize(el)
  }
  const ours = (n: Node) => (n instanceof Element ? n : n.parentElement)?.closest('.sb-frame, .sb')
  const changes = new MutationObserver(note)
  const fresh = new Set<Element>()
  function note(list: MutationRecord[]) {
    let any = false
    for (const m of list) {
      if (ours(m.target)) continue
      any = true
      if (m.type !== 'childList') continue
      if (all.has(m.target as Element)) watchSize(m.target as Element)
      for (const n of m.addedNodes) if (n instanceof Element) fresh.add(n)
    }
    if (any) plan()
  }
  function update() {
    planned = false
    note(changes.takeRecords())
    for (const n of fresh) if (n.isConnected) {
      find(n)
      for (const e of n.querySelectorAll(KINDS)) find(e)
    }
    fresh.clear()
    for (const [el, bars] of all) {
      if (el.isConnected) bars.update()
      else {
        bars.remove()
        sizes.unobserve(el)
        all.delete(el)
      }
    }
    changes.takeRecords() // what was changed here
    planned = false
  }
  changes.observe(app, { childList: true, characterData: true, attributes: true, attributeFilter: ['class', 'style', 'open', 'hidden', 'rows', 'width', 'height'], subtree: true })
  app.addEventListener('scroll', (e) => all.get(e.target as Element)?.scrolled(), { capture: true, passive: true })
  for (const type of ['input', 'load', 'toggle']) app.addEventListener(type, plan, true)
  addEventListener('resize', plan)
  document.fonts.addEventListener('loadingdone', plan)
}
