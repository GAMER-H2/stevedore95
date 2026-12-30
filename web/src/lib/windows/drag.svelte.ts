// Dragging files between File Explorer windows and the desktop, with the rules of Windows:
// they move on the same disk and are copied to another one. Ctrl always copies, Shift always moves, and both make
// shortcuts.
//
// An element with data-drop takes files into the folder it names.
// One with data-spring is clicked when files are held over it.
import type { IconName } from '../../ui/icons'
import { get, q } from '../api'
import { desk, inside, remove, shortcutName, transfer, writable } from '../files.svelte'
import { join, parent } from '../format'
import { BIN } from '../recycle.svelte'
import { scale } from '../look/scale.svelte'

export interface Dragged { path: string; name: string; /** What it is called on the screen. */ title: string; icon: IconName }
export const drag = $state({
  /** Empty when nothing is dragged. */
  items: [] as Dragged[],
  x: 0, y: 0,
  /** Where it would go, and how. */
  to: '', how: 'none' as 'move' | 'copy' | 'link' | 'none',
})

interface Hooks {
  /** While moving, with the way it went on the page. over is the folder under the pointer. */
  move?: (dx: number, dy: number, over: string) => void
  /** At the end. True if that was all, so that the files stay where they are. */
  drop?: (dx: number, dy: number, over: string, copy: boolean) => boolean
  /** Always runs last. */
  end?: () => void
}
/** Set by the desktop: gives files their places on it. */
export const arrive = { at: (_names: string[], _x: number, _y: number): void => {} }

const disks = new Map<string, string>()
async function diskOf(path: string) {
  if (!disks.has(path)) disks.set(path, await get<{ disk: string }>('/files/disk?path=' + q(path)).then((r) => r.disk, () => ''))
  return disks.get(path)!
}

/** Starts with pressing the button on something; nothing happens until the pointer moves. */
export function dragFrom(e: PointerEvent, items: Dragged[], hooks: Hooks = {}) {
  if (e.button !== 0 || !e.isPrimary) return
  const el = e.currentTarget as HTMLElement, { clientX: sx, clientY: sy, pointerId } = e
  let last = e, on = false, target: HTMLElement | null = null, held: HTMLElement | null = null, since = 0, timer = 0
  const way = () => [(last.clientX - sx) / scale.z, (last.clientY - sy) / scale.z] as const
  const from = items.length ? parent(items[0]!.path) : ''

  const decide = (k: { ctrlKey: boolean; altKey: boolean; shiftKey: boolean }, over: string): typeof drag.how => {
    if (over === BIN && items.length) return writable(from) ? 'move' : 'none'
    if (!items.length || !over || !writable(over) || items.some((i) => inside(over, i.path))) return 'none'
    if (k.ctrlKey && k.shiftKey) return 'link'
    if (k.ctrlKey || k.altKey || !writable(from)) return 'copy'
    if (over === from) return 'none'
    if (k.shiftKey) return 'move'
    const [a, b] = [disks.get(from), disks.get(over)]
    return a && b && a !== b ? 'copy' : 'move'
  }
  const look = (k: { ctrlKey: boolean; altKey: boolean; shiftKey: boolean }) => {
    const under = document.elementFromPoint(last.clientX, last.clientY)
    const spring = under?.closest<HTMLElement>('[data-spring]') ?? null
    if (spring !== held) ((held = spring), (since = Date.now()))
    const found = under?.closest<HTMLElement>('[data-drop], [data-win]') ?? null
    const now = found?.dataset.drop ? found : null
    if (now !== target) {
      target?.classList.remove('droptarget')
      target = now
    }
    drag.to = target?.dataset.drop ?? ''
    if (drag.to && drag.to !== BIN && items.length) for (const p of [from, drag.to]) if (!disks.has(p)) void diskOf(p).then(() => on && look(k))
    drag.how = decide(k, drag.to)
    target?.classList.toggle('droptarget', drag.how !== 'none')
    document.documentElement.dataset.drag = !items.length || (drag.to === desk.path && from === desk.path && drag.how === 'none') ? 'own' : drag.how
    drag.x = last.clientX / scale.z
    drag.y = last.clientY / scale.z
    hooks.move?.(...way(), drag.to)
  }
  const tick = () => {
    if (held && Date.now() - since > 700) {
      held.click()
      held = null
      since = Infinity
    }
    const pane = document.elementFromPoint(last.clientX, last.clientY)?.closest<HTMLElement>('[data-scroll]')
    if (!pane) return
    const r = pane.getBoundingClientRect(), edge = 24 * scale.k * scale.z
    if (last.clientY < r.top + edge) pane.scrollTop -= 12
    else if (last.clientY > r.bottom - edge) pane.scrollTop += 12
  }
  const move = (m: PointerEvent) => {
    if (m.pointerId !== pointerId) return
    last = m
    if (!on) {
      if (Math.hypot(...way()) < 5) return
      on = true
      disks.clear()
      drag.items = items
      if (el.isConnected) el.setPointerCapture(pointerId) // also over pages inside windows
      timer = window.setInterval(tick, 50)
    }
    look(m)
  }
  const key = (k: KeyboardEvent) => {
    if (!on) return
    if (k.key === 'Escape') {
      k.preventDefault()
      k.stopPropagation()
      return stop()
    }
    look(k)
  }
  const up = async (u: PointerEvent) => {
    if (u.pointerId !== pointerId) return
    if (!on) return stop()
    last = u
    look(u)
    const over = drag.to, [dx, dy] = way(), copy = u.ctrlKey || u.altKey, keys = { ctrlKey: u.ctrlKey, altKey: u.altKey, shiftKey: u.shiftKey }
    stop(() => hooks.drop?.(dx, dy, over, copy) || void give(over, keys, u.clientX / scale.z, u.clientY / scale.z))
  }
  async function give(over: string, keys: Parameters<typeof decide>[0], x: number, y: number) {
    if (decide(keys, over) === 'none') return
    if (over === BIN) return remove(from, items.map((i) => i.name), 'recycle')
    await Promise.all([diskOf(from), diskOf(over)])
    const how = decide(keys, over)
    if (how === 'none') return
    if (over === desk.path && over !== from) arrive.at(items.map((i) => (how === 'link' ? shortcutName(i.path) : i.name)), x, y)
    await transfer(items.map((i) => i.path), over, how)
  }
  const cancel = (c: Event) => (c as PointerEvent).pointerId === pointerId && stop()
  const stop = (then?: () => void) => {
    removeEventListener('pointermove', move, true)
    removeEventListener('pointerup', up, true)
    removeEventListener('pointercancel', cancel, true)
    removeEventListener('keydown', key, true)
    removeEventListener('keyup', key, true)
    clearInterval(timer)
    target?.classList.remove('droptarget')
    delete document.documentElement.dataset.drag
    Object.assign(drag, { items: [], to: '', how: 'none' })
    if (on) noClick()
    on = false
    then?.()
    hooks.end?.()
  }
  addEventListener('pointermove', move, true)
  addEventListener('pointerup', up, true)
  addEventListener('pointercancel', cancel, true)
  addEventListener('keydown', key, true)
  addEventListener('keyup', key, true)
}

/** Letting go of what was dragged is no click. */
function noClick() {
  const eat = (c: Event) => c.stopPropagation()
  addEventListener('click', eat, true)
  setTimeout(() => removeEventListener('click', eat, true))
}

/** Draws a frame with the mouse around the things to choose. They have their name in data-name. */
export function band(e: PointerEvent, choose: (names: string[]) => void, before: string[]) {
  const box = e.currentTarget as HTMLElement
  const thing = (e.target as Element).closest('[data-name], [data-win], button, input, th, .sb')
  if (e.button !== 0 || e.pointerType === 'touch' || (thing && box.contains(thing))) return
  const keep = e.ctrlKey || e.metaKey ? before : [], sx = e.clientX, sy = e.clientY, top = box.scrollTop
  let frame: HTMLElement | null = null
  const move = (m: PointerEvent) => {
    if (!frame && Math.hypot(m.clientX - sx, m.clientY - sy) < 5) return
    if (!frame) {
      frame = document.createElement('div')
      frame.className = 'band'
      document.getElementById('app')!.append(frame)
    }
    const r = box.getBoundingClientRect(), y0 = sy - (box.scrollTop - top) * scale.z
    const [l, rt] = [sx, m.clientX].sort((a, b) => a - b).map((x) => Math.max(r.left, Math.min(r.right, x))) as [number, number]
    const [t, b] = [y0, m.clientY].sort((a, c) => a - c).map((y) => Math.max(r.top, Math.min(r.bottom, y))) as [number, number]
    Object.assign(frame.style, { left: l / scale.z + 'px', top: t / scale.z + 'px', width: (rt - l) / scale.z + 'px', height: (b - t) / scale.z + 'px' })
    const hit = [...box.querySelectorAll<HTMLElement>('[data-name]')].filter((x) => {
      const q = x.getBoundingClientRect()
      return q.left < rt && q.right > l && q.top < b && q.bottom > t
    }).map((x) => x.dataset.name!)
    choose([...new Set([...keep, ...hit])])
  }
  const stop = () => {
    removeEventListener('pointermove', move, true)
    removeEventListener('pointerup', stop, true)
    removeEventListener('pointercancel', stop, true)
    if (frame) noClick()
    frame?.remove()
  }
  addEventListener('pointermove', move, true)
  addEventListener('pointerup', stop, true)
  addEventListener('pointercancel', stop, true)
}

export const dragged = (dir: string, list: Omit<Dragged, 'path'>[]): Dragged[] => list.map((e) => ({ ...e, path: join(dir, e.name) }))
