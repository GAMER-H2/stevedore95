// Centred text starts on half a pixel whenever the space around it is odd, and is then drawn blurred.
// CSS can't see that, so this moves such text by the missing half.
import { scale } from './scale.svelte'

const CENTRED = 'button:not(.tray, .tool, .icon, .entry, .tabs *), .label, .name, .day'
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
/** Browsers put the columns of a table between pixels, so they get whole widths. The last one takes what is left. */
function columns(table: HTMLElement) {
  const cells = [...(table.querySelector('tr')?.children ?? [])] as HTMLElement[]
  const edges = () => cells.map((c) => c.getBoundingClientRect().left / scale.z)
  if (edges().every((x) => Math.abs(x - Math.round(x)) < 0.05)) return
  for (const c of cells) c.style.width = ''
  const wide = cells.map((c) => Math.ceil(c.getBoundingClientRect().width / scale.z - 0.05))
  const rest = Math.round(table.getBoundingClientRect().width / scale.z) - wide.slice(0, -1).reduce((a, b) => a + b, 0)
  cells.forEach((c, i) => (c.style.width = `${i < cells.length - 1 ? wide[i] : Math.max(1, rest)}px`))
}
let tables = false
function lookTables(app: HTMLElement) {
  if (tables) return
  tables = true
  requestAnimationFrame(() => {
    tables = false
    for (const t of app.querySelectorAll<HTMLElement>('table.list')) columns(t)
  })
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
    lookTables(app)
    for (const m of all) {
      if (m.type === 'characterData') m.target.parentElement && look(m.target.parentElement)
      else if (m.addedNodes.length) look(m.target as Element)
    }
  }).observe(app, { childList: true, characterData: true, subtree: true })
  const all = () => (look(app), lookTables(app))
  document.fonts.addEventListener('loadingdone', all)
  addEventListener('resize', all)
  addEventListener('pointerup', () => setTimeout(all)) // a window may have another size
}
