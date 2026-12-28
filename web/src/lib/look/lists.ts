// The lists of drop-down fields. Browsers draw those of <select> themselves and hardly let them be styled, so they are
// drawn here instead. The <select> stays: it has the value, the keyboard and the events. Touch screens keep their own.
import { d, scale } from './scale.svelte'

export function drawLists(app: HTMLElement) {
  let field: HTMLSelectElement | null = null
  let list: HTMLElement | null = null
  let place = ''
  let at = -1, touch = false, typed = '', last = 0, watch = 0

  const usable = (i: number) => !!field?.options[i] && !field.options[i]!.disabled
  const where = (s: Element) => (({ left, top }) => `${left} ${top}`)(s.getBoundingClientRect())
  const rows = () => [...list!.querySelectorAll<HTMLElement>('.option')]

  function close() {
    clearInterval(watch)
    list?.remove()
    field?.removeAttribute('aria-expanded')
    field = list = null
  }
  function mark(i: number, scroll = true) {
    at = i
    rows().forEach((r, n) => {
      r.classList.toggle('sel', n === i)
      r.setAttribute('aria-selected', String(n === i))
      if (n === i && scroll) r.scrollIntoView({ block: 'nearest' })
    })
  }
  function set(s: HTMLSelectElement, i: number) {
    if (i < 0 || i === s.selectedIndex) return
    s.selectedIndex = i
    for (const type of ['input', 'change']) s.dispatchEvent(new Event(type, { bubbles: true }))
  }
  function pick(i: number) {
    const s = field!
    if (i >= 0 && !usable(i)) return
    close()
    set(s, i)
  }
  function show(s: HTMLSelectElement) {
    close()
    field = s
    s.setAttribute('aria-expanded', 'true')
    list = document.createElement('div')
    list.className = 'droplist' + (s.closest('.readable') ? ' readable' : '')
    list.setAttribute('role', 'listbox')
    const items = document.createElement('div')
    items.className = 'items'
    ;[...s.options].forEach((o, i) => {
      const row = document.createElement('div')
      row.className = o.disabled ? 'option off' : 'option'
      row.setAttribute('role', 'option')
      row.textContent = o.label || '\u00a0'
      row.addEventListener('pointermove', () => i !== at && usable(i) && mark(i, false))
      row.addEventListener('mouseup', (e) => e.button === 0 && pick(i)) // also after pressing, moving here and letting go
      items.append(row)
    })
    list.append(items)
    list.addEventListener('mousedown', (e) => e.preventDefault()) // the field keeps the keyboard
    app.append(list)
    const r = s.getBoundingClientRect(), z = scale.z, top = r.top / z, bottom = r.bottom / z
    const under = scale.h - bottom, room = Math.max(under, top) - d(4)
    list.style.minWidth = `${r.width / z}px`
    list.style.maxHeight = `${Math.min(d(260), room)}px`
    const up = list.offsetHeight > under
    list.classList.toggle('up', up)
    Object.assign(list.style, { left: `${Math.max(0, Math.min(r.left / z, scale.w - list.offsetWidth))}px`, top: `${up ? top - list.offsetHeight : bottom}px` })
    mark(s.selectedIndex)
    place = where(s)
    watch = window.setInterval(() => (!s.isConnected || s.disabled) && close(), 200)
  }
  /** The next one that can be picked. */
  function step(from: number, by: number) {
    const n = field!.options.length, way = Math.sign(by)
    let i = Math.max(0, Math.min(n - 1, from + by))
    while (i >= 0 && i < n && !usable(i)) i += way
    return usable(i) ? i : from
  }

  addEventListener('pointerdown', (e) => {
    touch = e.pointerType === 'touch'
    if (list && !list.contains(e.target as Node) && e.target !== field) close()
  }, true)
  app.addEventListener('mousedown', (e) => {
    const s = (e.target as Element).closest?.('select')
    if (!s || s.disabled || touch || e.button) return
    e.preventDefault()
    if (field === s) return close()
    s.focus()
    show(s)
  }, true)
  addEventListener('keydown', (e) => {
    const s = e.target as HTMLSelectElement
    if (!(s instanceof HTMLSelectElement) || s.disabled || e.ctrlKey || e.metaKey) return
    const done = () => (e.preventDefault(), e.stopPropagation())
    const arrow = e.key === 'ArrowDown' ? 1 : e.key === 'ArrowUp' ? -1 : 0
    if (!list) {
      if (e.key === ' ' || e.key === 'F4' || (e.altKey && arrow)) return done(), show(s)
      if (!arrow || e.altKey) return
      done()
      field = s
      const i = step(s.selectedIndex, arrow)
      field = null
      return set(s, i)
    }
    if (e.key === 'Tab') return pick(at)
    if (e.key === 'Escape') return done(), close()
    if (e.key === 'Enter' || (e.key === ' ' && !typed) || e.key === 'F4' || (e.altKey && arrow)) return done(), pick(at)
    const by = arrow || ({ PageDown: 10, PageUp: -10, Home: -1e6, End: 1e6 } as Record<string, number>)[e.key]
    if (by) return done(), mark(step(at, by))
    if (e.altKey || [...e.key].length !== 1) return
    done()
    // Typing finds what starts with it; the same letter again goes on to the next one.
    typed = e.timeStamp - last > 800 ? e.key : typed + e.key
    last = e.timeStamp
    const all = [...s.options].map((o) => o.label.toLowerCase()), same = [...typed].every((c) => c === typed[0]), want = (same ? typed[0]! : typed).toLowerCase()
    for (let n = 0; n < all.length; n++) {
      const i = (at + (same ? 1 : 0) + n + all.length) % all.length
      if (all[i]!.startsWith(want) && usable(i)) return mark(i)
    }
  }, true)
  app.addEventListener('focusout', (e) => e.target === field && close())
  addEventListener('scroll', (e) => field && list && !list.contains(e.target as Node) && where(field) !== place && close(), true)
  for (const type of ['resize', 'blur'] as const) addEventListener(type, close)
}
