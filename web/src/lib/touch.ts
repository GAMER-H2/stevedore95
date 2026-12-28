// Touch screens. Holding a finger still is the right mouse button: browsers on iPhones have no event for that, so it is
// made here, and whatever answers it takes the finger (claim), so that letting go isn't a click as well.
const HOLD = 500, STILL = 10 // milliseconds, and browser pixels

let finger: { id: number; on: EventTarget; x: number; y: number; timer: number } | null = null
/** The finger did its work, and the rest of what it does is ignored until the next one. */
let used = false
let last = ''

/** Whether the last click was a tap. */
export const tapped = () => last === 'touch'

/** Takes the finger that is on the screen: for everything else, it is gone. False if there is none. */
export function claim(): boolean {
  if (!finger || used) return false
  const { id, on, timer } = finger
  used = true
  clearTimeout(timer)
  const to = on instanceof Node && on.isConnected ? on : window
  to.dispatchEvent(new PointerEvent('pointercancel', { pointerId: id, pointerType: 'touch', isPrimary: true, bubbles: true }))
  return true
}

/** For things that open with a double click: with a finger, one tap does. */
export const opens = (open: () => unknown, click?: (e: MouseEvent) => unknown) => ({
  onclick: (e: MouseEvent) => (tapped() ? e.detail < 2 && open() : click?.(e)), // tapping twice opens it once
  ondblclick: () => !tapped() && open(),
})

export function followFingers() {
  const eat = (e: Event) => (e.preventDefault(), e.stopImmediatePropagation())
  addEventListener('pointerdown', (e) => {
    last = e.pointerType
    clearTimeout(finger?.timer)
    if (e.pointerType !== 'touch') return void ((finger = null), (used = false))
    if (!e.isPrimary) return // two fingers are no right click
    used = false
    const { pointerId: id, clientX: x, clientY: y } = e, on = e.target!
    const hold = () => on.dispatchEvent(new MouseEvent('contextmenu', { bubbles: true, cancelable: true, clientX: x, clientY: y, button: 2 }))
    finger = { id, on, x, y, timer: window.setTimeout(hold, HOLD) }
  }, true)
  addEventListener('pointermove', (e) => {
    if (e.pointerId !== finger?.id) return
    if (used) e.stopImmediatePropagation()
    else if (Math.hypot(e.clientX - finger.x, e.clientY - finger.y) > STILL) clearTimeout(finger.timer)
  }, true)
  for (const type of ['pointerup', 'pointercancel'] as const) addEventListener(type, (e) => {
    if (!e.isTrusted || e.pointerId !== finger?.id) return
    if (used) e.stopImmediatePropagation()
    clearTimeout(finger.timer)
    finger = null
  }, true)
  // Browsers with an event of their own.
  addEventListener('contextmenu', (e) => {
    if (used) eat(e)
    else if (e.isTrusted) clearTimeout(finger?.timer)
  }, true)
  for (const type of ['mousedown', 'mouseup', 'click', 'dblclick'] as const) addEventListener(type, (e) => used && e.isTrusted && e.detail && eat(e), true)
}

/** Scrolls something that the browser can't, with a finger. `by` gets the way in browser pixels. */
export const fling = (by: (way: number, e: PointerEvent) => void) => (el: HTMLElement) => {
  let id = -1, y = 0, at = 0, speed = 0, on = false, frame = 0
  const down = (e: PointerEvent) => {
    cancelAnimationFrame(frame)
    if (e.pointerType !== 'touch' || !e.isPrimary) return
    ;[id, y, at, speed, on] = [e.pointerId, e.clientY, e.timeStamp, 0, false]
  }
  const move = (e: PointerEvent) => {
    const way = y - e.clientY
    if (e.pointerId !== id || (!on && Math.abs(way) < STILL)) return
    if (on) speed = 0.7 * speed + (0.3 * way) / Math.max(1, e.timeStamp - at)
    else el.setPointerCapture(id)
    on = true
    ;[y, at] = [e.clientY, e.timeStamp]
    by(way, e)
  }
  const up = (e: PointerEvent) => {
    if (e.pointerId !== id) return
    id = -1
    if (!on || e.type === 'pointercancel' || e.timeStamp - at > 60) return
    let before = performance.now()
    const coast = (now: number) => {
      const time = Math.min(50, now - before)
      before = now
      by(speed * time, e)
      speed *= Math.exp(-time / 325)
      if (Math.abs(speed) > 0.02) frame = requestAnimationFrame(coast)
    }
    frame = requestAnimationFrame(coast)
  }
  el.addEventListener('pointerdown', down)
  el.addEventListener('pointermove', move)
  for (const type of ['pointerup', 'pointercancel'] as const) el.addEventListener(type, up)
  return () => cancelAnimationFrame(frame)
}
