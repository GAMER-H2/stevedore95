<script lang="ts">
  // The page of a Docker app in a window. It comes from another port of the server, so it can't reach the desktop.
  import { launch } from '../../lib/actions'
  import { post, q } from '../../lib/api'
  import { webUrl } from '../../lib/format'
  import { t } from '../../lib/i18n'
  import { poll, server } from '../../lib/state.svelte'
  import { focus, wm, type Win } from '../../lib/windows/wm.svelte'
  import Icon from '../../ui/Icon.svelte'
  let { win, name, page: key }: { win: Win; name: string; /** Of its pages; without it, the default one. */ page?: string } = $props()
  interface Page { port: number; reached: boolean }
  let frame = $state<HTMLIFrameElement>()
  let url = $state('')
  let error = $state('')
  let turn = $state(0)
  let since = 0
  const app = $derived(server.containers.find((c) => c.name === name))
  const link = $derived(key ? app?.pages.find((p) => p.key === key) : undefined)
  const host = location.hostname.includes(':') ? `[${location.hostname.replace(/[[\]]/g, '')}]` : location.hostname

  async function ask() {
    if (!app) return
    try {
      const page = await post<Page>(`/apps/${q(name)}/window${key ? '?page=' + key : ''}`)
      let to = webUrl(app, host, link)!
      if (page.port) {
        const path = new URL(to).pathname + new URL(to).search
        to = `${location.protocol}//${(link ?? app.web)?.host ? new URL(to).hostname : host}:${page.port}${path}`
      }
      if (location.protocol === 'https:' && to.startsWith('http:')) error = t`This app has no HTTPS, and browsers don't show such a page inside one that has.`
      else if (!page.reached && since && Date.now() - since > 5000) error = t`Port ${page.port} of the server can't be reached. A firewall may be blocking it.`
      else {
        error = ''
        if (to !== url) [url, since] = [to, Date.now()]
      }
    } catch (e) {
      if (!url) error = (e as Error).message
    }
  }
  // The server closes the port when no window asks for it any more.
  $effect(() => (app ? poll(ask, 60_000) : undefined))
  $effect(() => {
    if (!url || error) return
    const timer = setTimeout(ask, 6000)
    return () => clearTimeout(timer)
  })
  $effect(() => {
    if (wm.active === win.id && url) frame?.focus()
  })
  // A click into the frame isn't seen here; the browser only says that the focus went there.
  const blurred = () => setTimeout(() => document.activeElement === frame && wm.active !== win.id && focus(win))
  function again() {
    error = ''
    since = url ? Date.now() : 0
    turn++
    ask()
  }
</script>

<svelte:window onblur={blurred} />
<div class="toolbar">
  <button class="tool" onclick={again}>{t`Reload`}</button>
  <button class="tool" disabled={!app} onclick={() => app && launch(app, 'tab', link)}>{t`Open in browser`}</button>
</div>
{#if error}
  <div class="body"><p class="row"><Icon name="warning" size={32} /><span class="grow selectable">{error}</span></p></div>
{:else if url}
  {#key turn}<iframe bind:this={frame} src={url} title={win.title} sandbox="allow-scripts allow-same-origin allow-forms allow-modals allow-popups allow-popups-to-escape-sandbox allow-downloads allow-pointer-lock allow-presentation"
    allow="fullscreen; autoplay; clipboard-read; clipboard-write; encrypted-media; picture-in-picture; gamepad"></iframe>{/key}
{:else}<div class="body">{t`Loading...`}</div>{/if}

<style>
  iframe { flex: 1; min-height: 0; width: 100%; border: 0; background: #fff; }
</style>
