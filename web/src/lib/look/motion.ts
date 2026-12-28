// How windows appear, move away and close. A theme draws most of it itself, with animations for the classes opening,
// closing, minimising and restoring. "windows" in its stevedore95.json picks the rest: with 95 and xp a title bar
// flies between the window and the taskbar, with 7 windows change their size smoothly.
import { tick } from 'svelte'
import { scale } from './scale.svelte'
import { theme } from './theme.svelte'
import { wm } from '../windows/wm.svelte'

const still = () => matchMedia('(prefers-reduced-motion: reduce)').matches || document.hidden

/** No theme can keep a window longer than this, not even with an animation that never ends. */
const LIMIT = 500
const running = (el: Element) => el.getAnimations().filter((a) => a instanceof CSSAnimation)
/** Settles when the animations that the styles gave to an element are over; at once if there are none. */
export async function played(el: Element) {
  await tick()
  await Promise.race([Promise.allSettled(running(el).map((a) => a.finished)), new Promise((ok) => setTimeout(ok, LIMIT))])
}

/** For out: in Svelte: keeps an element until the theme's animation for closing is over. */
export function leave(el: HTMLElement, { id }: { id?: number } = {}) {
  // Logging off takes all windows away at once.
  if (still() || (id !== undefined && wm.windows.some((w) => w.id === id))) return { duration: 0 }
  el.classList.remove('opening', 'restoring')
  el.classList.add('closing')
  return { duration: Math.min(LIMIT, Math.max(0, ...running(el).map((a) => Number(a.effect?.getComputedTiming().endTime) || 0))) }
}

const button = (id: number) => document.querySelector(`[data-task="${id}"]`)

/** Tells the styles where the window's button on the taskbar is, from the middle of the window: --task-x and --task-y. */
export function aim(el: HTMLElement, id: number) {
  const b = button(id)?.getBoundingClientRect(), w = el.getBoundingClientRect()
  if (!b || !w.width) return
  el.style.setProperty('--task-x', `${(b.left + b.width / 2 - w.left - w.width / 2) / scale.z}px`)
  el.style.setProperty('--task-y', `${(b.top + b.height / 2 - w.top - w.height / 2) / scale.z}px`)
}

export const taskRect = (id: number) => button(id)?.getBoundingClientRect()
/** A title bar flies from one place to another. */
export async function fly(title: HTMLElement, from: DOMRect, to: DOMRect) {
  if (still() || !from.width || !to.width) return
  // In an empty window of its own, where the same styles apply. The real one may be hidden.
  const g = title.parentElement!.cloneNode(false) as HTMLElement, copy = title.cloneNode(true) as HTMLElement, z = scale.z
  g.classList.remove('flying', 'minimising', 'max')
  copy.classList.add('active')
  copy.querySelectorAll('button').forEach((b) => b.remove())
  for (const a of ['data-win', 'role', 'aria-label', 'tabindex']) g.removeAttribute(a)
  g.setAttribute('aria-hidden', 'true')
  g.style.cssText = 'position: fixed; z-index: 85000; left: 0; top: 0; display: flex; padding: 0; background: none; box-shadow: none; overflow: hidden; pointer-events: none'
  copy.style.margin = '0'
  g.append(copy)
  const height = title.offsetHeight
  const at = (r: DOMRect) => ({ transform: `translate(${r.left / z}px, ${r.top / z}px)`, width: `${r.width / z}px`, height: `${Math.min(r.height / z, height)}px` })
  document.getElementById('app')!.append(g)
  await g.animate([at(from), at(to)], { duration: 220, easing: 'linear' }).finished.catch(() => {})
  g.remove()
}

/** From one size to another, as in Windows 7. */
export function grow(el: HTMLElement, from: DOMRect) {
  const to = el.getBoundingClientRect(), z = scale.z
  if (still() || !from.width || !to.width || (from.width === to.width && from.height === to.height && from.left === to.left && from.top === to.top)) return
  el.animate([
    { transformOrigin: '0 0', transform: `translate(${(from.left - to.left) / z}px, ${(from.top - to.top) / z}px) scale(${from.width / to.width}, ${from.height / to.height})`, opacity: 0.6 },
    { transformOrigin: '0 0', transform: 'none', opacity: 1 },
  ], { duration: 200, easing: 'cubic-bezier(.1,.8,.2,1)' })
}
export const moves = () => theme.windows
