// The kit for programs with a window: <script src="/stevedore95.js"></script>
// It gives the page the look of the desktop, and "stevedore95" to talk to it. See docs/programs.md.
(() => {
  'use strict'
  let next = 1
  const waiting = new Map()
  const send = (call, ...args) => new Promise((done, fail) => {
    const id = next++
    waiting.set(id, { done, fail })
    parent.postMessage({ stevedore95: 1, id, call, args }, '*')
  })
  // The page's address is /program/<secret>/..., and its service is below that.
  const base = location.pathname.split('/').slice(0, 3).join('/') + '/'

  const kit = {
    /** Settles when the desktop has answered: { id, name, version, language, locale, user, admin }. */
    ready: send('hello'),
    title: (text) => send('title', String(text)),
    icon: (name) => send('icon', String(name)),
    resize: (width, height) => send('resize', Number(width), Number(height)),
    close: () => send('close'),
    alert: (text, title) => send('alert', String(text), title && String(title)),
    confirm: (text, title) => send('confirm', String(text), title && String(title)),
    prompt: (text, value, title) => send('prompt', String(text), value === undefined ? '' : String(value), title && String(title)),
    /** Opens a web page in a new tab, or a folder of the server in the File Explorer. */
    open: (address) => send('open', String(address)),
    /** What this user saved: any JSON value for each key. */
    load: (key) => send('load', key),
    save: (key, value) => send('save', String(key), value === undefined ? null : JSON.parse(JSON.stringify(value))),
    /** Like fetch(), for the program's own service: stevedore95.fetch('/list'). */
    fetch: (path, init) => fetch(base + 'service/' + String(path).replace(/^\//, ''), init),
    /** The same address for a WebSocket. */
    socket: (path, protocols) => new WebSocket(location.origin.replace(/^http/, 'ws') + base + 'service/' + String(path).replace(/^\//, ''), protocols),
    /** Set this to keep the window open: return false, or a promise of false. */
    beforeClose: null,
  }
  window.stevedore95 = kit

  const style = document.createElement('style')
  document.head.prepend(style)
  function look(l) {
    style.textContent = l.css
    const root = document.documentElement
    for (const k in l.vars) root.style.setProperty(k, l.vars[k])
    root.lang = l.locale
    root.classList.toggle('touch', !!l.touch)
  }
  addEventListener('message', async (e) => {
    if (e.source !== parent || !e.data || e.data.stevedore95 !== 1) return
    const m = e.data
    if (m.look) look(m.look)
    if (m.ask === 'close') {
      let ok = true
      try {
        ok = !kit.beforeClose || (await kit.beforeClose()) !== false
      } catch (x) {
        console.error(x)
      }
      parent.postMessage({ stevedore95: 1, answer: m.id, ok }, '*')
    }
    const w = waiting.get(m.reply)
    if (!w) return
    waiting.delete(m.reply)
    m.error === undefined ? w.done(m.value) : w.fail(new Error(m.error))
  })
  // The desktop can't see what happens in here, so it is told.
  addEventListener('pointerdown', () => parent.postMessage({ stevedore95: 1, call: 'focus' }, '*'), true)
  addEventListener('keydown', (e) => {
    if (!(e.altKey || e.ctrlKey || e.metaKey) && !/^F\d+$/.test(e.code)) return
    const { code, key, altKey, ctrlKey, metaKey, shiftKey } = e
    parent.postMessage({ stevedore95: 1, call: 'key', args: [{ code, key, altKey, ctrlKey, metaKey, shiftKey }] }, '*')
    if (altKey && shiftKey) e.preventDefault()
  }, true)
  addEventListener('contextmenu', (e) => e.target.closest('input, textarea, a, img') || e.preventDefault())
})()
