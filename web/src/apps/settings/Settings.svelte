<script lang="ts">
  // Settings: one component for each tab. Those that change the form are saved together, with OK or Apply.
  import { untrack } from 'svelte'
  import { showError } from '../../lib/dialogs.svelte'
  import { choose, t } from '../../lib/i18n'
  import { scale as page, setSize } from '../../lib/look/scale.svelte'
  import { reload } from '../../lib/reload'
  import { isAdmin, session } from '../../lib/session.svelte'
  import { refreshApps, saveSettings, server } from '../../lib/state.svelte'
  import type { Settings } from '../../lib/types'
  import { close, type Win } from '../../lib/windows/wm.svelte'
  import About from './About.svelte'
  import Accounts from './Accounts.svelte'
  import Appearance from './Appearance.svelte'
  import Apps from './Apps.svelte'
  import Desktop from './Desktop.svelte'
  import Keyboard from './Keyboard.svelte'
  import Server from './Server.svelte'
  import Sounds from './Sounds.svelte'

  let { win, tab: wanted }: { win: Win; tab?: string; section?: string } = $props()
  const tabs: Record<string, string> = {
    appearance: t`Appearance`, desktop: t`Desktop`, keyboard: t`Keyboard`, sounds: t`Sounds`, accounts: t`Accounts`,
    ...(isAdmin() && { apps: t`Apps`, server: t`Server` }), about: t`About`,
  }
  const tab = $derived(wanted && wanted in tabs ? wanted : 'appearance')
  // svelte-ignore state_referenced_locally
  let form = $state({ ...server.settings! })
  // Settings can also change elsewhere: tiling and pins on the taskbar, a wallpaper from File Explorer.
  let known: Record<string, unknown> = $state.snapshot(server.settings!) as never
  $effect(() => {
    if (!server.settings) return
    const now = $state.snapshot(server.settings) as unknown as Record<string, unknown>
    untrack(() => {
      const to = form as unknown as Record<string, unknown>
      for (const k in now) if (JSON.stringify(now[k]) !== JSON.stringify(known[k])) to[k] = k === 'sounds' ? merged(known[k], now[k], form.sounds) : now[k]
      known = now
    })
  })
  /** New and deleted sounds, without losing choices that weren't applied yet. */
  function merged(old: unknown, now: unknown, mine: Settings['sounds']) {
    const a = (old ?? {}) as Record<string, string>, b = (now ?? {}) as Record<string, string>, out = { ...mine }
    for (const k of new Set([...Object.keys(a), ...Object.keys(b)])) if (a[k] !== b[k]) k in b ? (out[k] = b[k]!) : delete out[k]
    return out
  }
  let size = $state(page.size)
  const dirty = $derived(size !== page.size || JSON.stringify(form) !== JSON.stringify(server.settings))

  async function apply(): Promise<boolean> {
    if (size !== page.size) setSize(size)
    try {
      await saveSettings({ ...form })
      form = { ...server.settings! }
      session.serverName = form.serverName
      if (choose(form.language) && !reload()) throw new Error(t`There is too much unsaved text to keep. Save it, then reload the page.`)
      refreshApps().catch(() => {})
      return true
    } catch (e) {
      showError(e, t`Settings`)
      return false
    }
  }

  /** With tabs in two rows, the row of the chosen one is in front. */
  function front(el: HTMLElement) {
    void [tab, win.w]
    const see = () => {
      el.classList.remove('turn')
      const sel = el.querySelector<HTMLElement>('.sel'), last = el.lastElementChild as HTMLElement
      el.classList.toggle('turn', !!sel && sel.offsetTop + sel.offsetHeight / 2 < last.offsetTop)
    }
    see()
    const o = new ResizeObserver(see)
    o.observe(el)
    return () => o.disconnect()
  }
  /** Scrolls to the part that openSettings asked for, and stays there while parts above it still load. */
  function aim(el: HTMLElement) {
    const section = win.props.section as string | undefined
    void tab
    if (!section) return
    const go = () => {
      const to = el.querySelector(`[data-section="${section}"]`)
      if (to) el.scrollTop += to.getBoundingClientRect().top - el.getBoundingClientRect().top - 8
    }
    const o = new ResizeObserver(go)
    for (const c of el.children) o.observe(c)
    go()
    const done = () => void (win.props.section = undefined)
    const timer = setTimeout(done, 1000)
    el.addEventListener('wheel', done, { passive: true })
    el.addEventListener('pointerdown', done)
    return () => {
      o.disconnect()
      clearTimeout(timer)
      el.removeEventListener('wheel', done)
      el.removeEventListener('pointerdown', done)
    }
  }
</script>

<div class="col settings">
  <div class="tabs" role="tablist" {@attach front}>
    {#each Object.entries(tabs) as [x, name] (x)}<button role="tab" aria-selected={tab === x} class={{ sel: tab === x }} onclick={() => (win.props.tab = x)}>{name}</button>{/each}
  </div>
  <div class="sheet panel" role="tabpanel" {@attach aim}>
    {#if tab === 'appearance'}<Appearance bind:form id={win.id} />
    {:else if tab === 'desktop'}<Desktop bind:form bind:size id={win.id} />
    {:else if tab === 'keyboard'}<Keyboard bind:keys={form.keys} />
    {:else if tab === 'sounds'}<Sounds bind:form id={win.id} />
    {:else if tab === 'accounts'}<Accounts bind:form id={win.id} />
    {:else if tab === 'apps'}<Apps bind:form id={win.id} />
    {:else if tab === 'server'}<Server bind:form id={win.id} />
    {:else}<About />{/if}
  </div>
  <div class="row end" style="padding-top: 8px"><button class="default" onclick={async () => (!dirty || (await apply())) && close(win)}>{t`OK`}</button><button onclick={() => close(win)}>{t`Cancel`}</button><button disabled={!dirty} onclick={apply}>{t`Apply`}</button></div>
</div>

<style>
  .settings { flex: 1; padding: 8px; }
  .sheet { flex: 1; min-height: 0; overflow: auto; padding: 14px 12px; display: flex; flex-direction: column; }
</style>
