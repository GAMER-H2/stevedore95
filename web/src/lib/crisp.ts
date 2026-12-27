// Centred text starts on half a pixel whenever the space around it is odd, and is then drawn blurred.
// CSS can't see that, so this moves such text by the missing half.
import { scale } from './scale.svelte'

const CENTRED = 'button:not(.tray, .tool, .icon, .entry, .tabs *), .label, .name'
let todo: Set<Element> | null = null

function start(el: Element) {
  const walk = document.createTreeWalker(el, NodeFilter.SHOW_TEXT)
  for (let t = walk.nextNode(); t; t = walk.nextNode()) if (t.nodeValue!.trim()) {
    const r = document.createRange()
    r.selectNodeContents(t)
    return r.getClientRects()[0]?.left
  }
}
function run() {
  const list = [...todo!].filter((e) => e.isConnected)
  todo = null
  const off = list.filter((e) => {
    const x = (start(e) ?? 0) / scale.z
    return Math.abs(Math.abs(x - Math.round(x)) - 0.5) < 0.1
  }) as HTMLElement[]
  for (const e of off) e.style.textIndent = e.style.textIndent ? '' : '1px'
}
function look(el: Element) {
  if (!todo) {
    todo = new Set()
    requestAnimationFrame(run)
  }
  const own = el.closest(CENTRED)
  if (own) todo.add(own)
  else for (const e of el.querySelectorAll(CENTRED)) todo.add(e)
}

export function keepCrisp(app: HTMLElement) {
  new MutationObserver((all) => {
    for (const m of all) {
      if (m.type === 'characterData') m.target.parentElement && look(m.target.parentElement)
      else if (m.addedNodes.length) look(m.target as Element)
    }
  }).observe(app, { childList: true, characterData: true, subtree: true })
  const all = () => look(app)
  document.fonts.addEventListener('loadingdone', all)
  addEventListener('resize', all)
  addEventListener('pointerup', () => setTimeout(all)) // a window may have another size
}
