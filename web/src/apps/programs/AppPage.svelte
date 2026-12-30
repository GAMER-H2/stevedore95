<script lang="ts">
  // The page of a Docker app in a window. It comes from another port of the server, so it can't reach the desktop.
  import { launch } from '../../lib/actions'
  import { post, q } from '../../lib/api'
  import { webUrl } from '../../lib/format'
  import { t } from '../../lib/i18n'
  import { Trail } from '../../lib/trail.svelte'
  import { poll, server } from '../../lib/state.svelte'
  import { focus, wm, type Win } from '../../lib/windows/wm.svelte'
  import Icon from '../../ui/Icon.svelte'
  import Step from '../../ui/Step.svelte'
  let { win, name, page: key }: { win: Win; name: string; /** Of its pages; without it, the default one. */ page?: string } = $props()
  interface Page { port: number; reached: boolean; direct: boolean }
  let frame = $state<HTMLIFrameElement>()
  let url = $state('')
  let error = $state('')
  let turn = $state(0)
  let since = 0
  const trail = new Trail(() => frame?.contentWindow)
  let works = false // the port was reached; after a pause it may be a new one that nothing has connected to
  let blocked = localStorage.getItem('s95-app-ports') === 'blocked'
  const app = $derived(server.containers.find((c) => c.name === name))
  const link = $derived(key ? app?.pages.find((p) => p.key === key) : undefined)
  const host = location.hostname.includes(':') ? `[${location.hostname.replace(/[[\]]/g, '')}]` : location.hostname

  async function ask() {
    if (!app) return
    try {
      const page = await post<Page>(`/apps/${q(name)}/window${key ? '?page=' + key : ''}`)
      let to = webUrl(app, host, link)!
      // A firewall may let the app's own port through, but not the one that adds the Back and Forward buttons.
      if (page.port && !blocked && page.reached) works = true
      const waited = page.port && !works && since ? Date.now() - since : 0
      if (page.direct && waited > 2500) block(true)
      if (page.port && !(blocked && page.direct)) {
        const path = new URL(to).pathname + new URL(to).search
        to = `${location.protocol}//${(link ?? app.web)?.host ? new URL(to).hostname : host}:${page.port}${path}`
      }
      if (location.protocol === 'https:' && to.startsWith('http:')) error = t`This app has no HTTPS, and browsers don't show such a page inside one that has.`
      else if (!page.direct && waited > 5000) error = t`Port ${page.port} of the server can't be reached. A firewall may be blocking it.`
      else {
        error = ''
        if (to !== url) {
          ;[url, since] = [to, Date.now()]
          trail.clear()
        }
      }
    } catch (e) {
      if (!url) error = (e as Error).message
    }
  }
  function block(on: boolean) {
    blocked = on
    if (on) localStorage.setItem('s95-app-ports', 'blocked')
    else localStorage.removeItem('s95-app-ports')
  }
  // The server closes the port when no window asks for it any more.
  $effect(() => (app ? poll(ask, 60_000) : undefined))
  $effect(() => {
    if (!url || error) return
    const timers = [3000, 6000].map((ms) => setTimeout(ask, ms))
    return () => timers.forEach(clearTimeout)
  })
  $effect(() => {
    if (wm.active === win.id && url) frame?.focus()
  })
  // A click into the frame isn't seen here; the browser only says that the focus went there.
  const blurred = () => setTimeout(() => document.activeElement === frame && wm.active !== win.id && focus(win))
  function again() {
    error = ''
    block(false)
    works = false
    url = ''
    since = 0
    trail.clear()
    turn++
    ask()
  }
  function heard(e: MessageEvent) {
    if (!url || e.source !== frame?.contentWindow || e.origin !== new URL(url).origin || !e.data?.stevedore95) return
    if (URL.parse(e.data.url)?.origin === e.origin) trail.heard(e.data)
  }
  const step = (back: boolean) => trail.go(back)
  // svelte-ignore state_referenced_locally
  win.nav = step
</script>

<svelte:window onblur={blurred} onmessage={heard} />
<div class="toolbar">
  <Step back={trail.back} forward={trail.forward} go={step} />
  <button class="tool" onclick={again}>{t`Reload`}</button>
  <button class="tool" disabled={!app} onclick={() => app && launch(app, 'tab', link)}>{t`Open in browser`}</button>
</div>
{#if error}
  <div class="body"><p class="row"><Icon name="warning" size={32} /><span class="grow selectable">{error}</span></p></div>
{:else if url}
  {#key turn}<iframe bind:this={frame} src={url} onload={() => trail.loaded()} title={win.title} sandbox="allow-scripts allow-same-origin allow-forms allow-modals allow-popups allow-popups-to-escape-sandbox allow-downloads allow-pointer-lock allow-presentation"
    allow="fullscreen; autoplay; clipboard-read; clipboard-write; encrypted-media; picture-in-picture; gamepad"></iframe>{/key}
{:else}<div class="body">{t`Loading...`}</div>{/if}

<style>
  iframe { flex: 1; min-height: 0; width: 100%; border: 0; background: #fff; }
</style>
