// Added to the pages of Docker apps in a window of Stevedore95, for its Back and Forward buttons. The window keeps the
// list of pages, see web/src/lib/trail.svelte.ts. This tells it where the page is, and moves when it says so.
(() => {
  document.currentScript?.remove()
  const nav = window.navigation
  if (!nav || parent === window || parent !== top) return // old browsers, and frames within the page
  const page = Math.random()
  let tries = 0
  function tell(what, url = location.href) {
    const key = nav.currentEntry?.key ?? ''
    parent.postMessage({ stevedore95: what, page, key, url }, '*')
    if (!key && tries++ < 20) setTimeout(tell, 100, 'here') // Firefox may need a moment, or never have one
  }
  addEventListener('message', (e) => {
    if (e.source !== parent || e.data?.stevedore95 !== 'go') return
    e.stopImmediatePropagation()
    const { key, url } = e.data
    // All windows share one history. If another one was used in between, the browser refuses to move this one, does
    // nothing, or has forgotten the page. It is then loaded in place of the current one.
    let moves = false
    const instead = () => {
      if (moves) return
      moves = true
      tell('instead', url)
      location.replace(url)
    }
    if (!nav.entries().some((x) => x.key === key)) return instead()
    nav.addEventListener('navigate', () => (moves = true), { once: true })
    const done = nav.traverseTo(key)
    done.committed.then(() => (moves = true), (e) => e.name === 'SecurityError' && instead())
    done.finished.catch(() => {})
    setTimeout(instead, 400)
  })
  nav.addEventListener('currententrychange', () => tell('here'))
  addEventListener('pageshow', () => tell('here'))
  tell('here')
})()
