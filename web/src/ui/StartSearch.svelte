<script lang="ts">
  // Start search: type a few letters and press Enter, like Spotlight.
  import { t } from '../lib/i18n'
  import { tick } from 'svelte'
  import { containerAction, launch, logs } from '../lib/actions'
  import { logoff, shutdown } from '../lib/power'
  import { openSettings, pinItem, programs } from '../lib/programs'
  import { calculate, rank, type Item } from '../lib/search'
  import { isAdmin, session } from '../lib/session.svelte'
  import { setTilingPref } from '../lib/shortcuts.svelte'
  import { server } from '../lib/state.svelte'
  import type { Container } from '../lib/types'
  import { open, showDesktop, wm } from '../lib/wm.svelte'
  import AppIcon from './AppIcon.svelte'
  import Icon from './Icon.svelte'
  import type { IconName } from './icons'
  import { menu, showMenu } from './menu.svelte'

  interface Found extends Item { kind: string; icon?: IconName; image?: string; app?: Container; run: () => unknown; pin?: boolean }

  // svelte-ignore state_referenced_locally
  let query = $state(wm.search ?? '')
  let at = $state(0)
  let input = $state<HTMLInputElement>()
  let list = $state<HTMLElement>()
  const before = document.activeElement as HTMLElement | null

  const KEY = 's95-used'
  const used: Record<string, number> = (() => {
    try {
      return JSON.parse(localStorage.getItem(KEY) ?? '{}')
    } catch {
      return {}
    }
  })()

  const setting = (tab: string, label: string, words: string): Found => ({ id: 'set:' + tab, label, words: words + ' settings', kind: t`Settings`, icon: 'settings', run: () => openSettings(tab) })
  const act = (id: string, label: string, icon: IconName, run: () => unknown, words = ''): Found => ({ id, label, icon, run, words, kind: t`Action` })
  const own = $derived<Found[]>(programs().map((p) => ({ ...p, kind: t`Program`, pin: true })))
  const items = $derived<Found[]>([
    ...own,
    ...server.containers.map((c) => ({ id: 'app:' + c.name, label: c.title, words: c.name, kind: c.state === 'running' ? t`App` : t`App, not running`, app: c, run: () => launch(c) })),
    setting(t`Display`, t`Wallpaper and Colours`, 'display wallpaper colours colors language background desktop clock pattern'),
    setting(t`Theme`, t`Theme`, 'theme look style skin windows xp 7 aero 95 icons fonts install'),
    setting(t`Screen Saver`, t`Screen Saver`, 'screen saver effect bubbles dvd toasters stars pipes'),
    setting(t`Windows`, t`Window Settings`, 'window tiling outline drag'),
    setting(t`Keyboard`, t`Keyboard Shortcuts`, 'keyboard shortcuts keys hotkeys'),
    setting(t`Sounds`, t`Sounds and Volume`, 'sounds volume audio mute'),
    setting(t`Password`, t`Change Password`, 'change password login'),
    setting(t`About`, t`About Stevedore95`, 'about version system information'),
    ...(isAdmin() ? [
      setting(t`General`, t`Server Name and Folders`, 'general server name folders media terminal account'),
      { ...setting(t`Apps`, t`Add/Remove Programs`, 'add remove programs apps update uninstall'), icon: 'programs' as const },
      setting(t`Docker`, t`Docker Settings`, 'docker images clean up prune'),
      setting('Tailscale', 'Tailscale', 'tailscale vpn remote access sign in connect internet exit node'),
      setting(t`Accounts`, t`User Accounts`, 'user accounts people permissions'),
    ] : []),
    act('desktop', t`Show Desktop`, 'computer', showDesktop, 'show desktop minimise minimize all'),
    act('tiling', server.settings?.tiling ? t`Turn Off Auto Tiling` : t`Turn On Auto Tiling`, 'programs', () => setTilingPref(!server.settings?.tiling), 'auto tiling tile windows'),
    act('logoff', t`Log Off`, 'logoff', logoff, 'log off logout sign out exit'),
    ...(isAdmin() ? [act('shutdown', t`Shut Down or Restart Server`, 'shutdown', shutdown, 'shut down restart server reboot power poweroff turn off')] : []),
    ...(isAdmin() || session.user?.runApps ? server.containers.flatMap((c) => {
      const verbs = c.state === 'running' ? ([['restart', t`Restart`], ['stop', t`Stop`]] as const) : ([['start', t`Start`]] as const)
      return verbs.map(([id, v]) => ({ id: `${id}:${c.name}`, label: `${v} ${c.title}`, words: `${id} ${c.name}`, verb: true, kind: t`Action`, app: c, run: () => containerAction(c, id) }))
    }) : []),
    ...(isAdmin() ? server.containers.map((c) => ({ id: 'log:' + c.name, label: t`Log of ${c.title}`, words: `log ${c.name}`, verb: true, kind: t`Action`, app: c, run: () => logs(c) })) : []),
  ])

  const found = $derived.by<Found[]>(() => {
    const q = query.trim()
    if (!q) return items.filter((i) => used[i.id]).sort((a, b) => used[b.id]! - used[a.id]!).slice(0, 5).concat(own).filter((x, i, a) => a.findIndex((y) => y.id === x.id) === i).slice(0, 12)
    const sum = calculate(q)
    return [
      ...(sum !== null ? [{ id: 'sum', label: `= ${sum}`, kind: t`Calculator`, icon: 'file' as const, run: () => {} }] : []),
      ...(q.startsWith('/') ? [{ id: 'path', label: q, kind: t`Open folder`, icon: 'folder' as const, run: () => open('explorer', { path: q }, { title: q, icon: 'folder' }) }] : []),
      ...rank(q, items, used),
    ]
  })

  function shut(restore = false) {
    wm.search = null
    if (restore && before?.isConnected) before.focus()
  }
  function choose(f: Found | undefined) {
    if (!f) return
    if (f.id === 'sum') {
      query = f.label.slice(2)
      input?.focus()
      return
    }
    if (f.id !== 'path') localStorage.setItem(KEY, JSON.stringify({ ...used, [f.id]: (used[f.id] ?? 0) + 1 }))
    shut()
    f.run()
  }
  async function move(to: number) {
    at = Math.max(0, Math.min(found.length - 1, to))
    await tick()
    list?.children[at]?.scrollIntoView({ block: 'nearest' })
  }
  function key(e: KeyboardEvent) {
    if (e.isComposing) return
    if (e.key === 'Escape') query ? ((query = ''), (at = 0)) : shut(true)
    else if (e.key === 'ArrowDown') move(at + 1)
    else if (e.key === 'ArrowUp') move(at - 1)
    else if (e.key === 'PageDown') move(at + 8)
    else if (e.key === 'PageUp') move(at - 8)
    else if (e.key === 'Enter') choose(found[at])
    else if (e.key !== 'Tab') return // Tab would leave the box
    e.preventDefault()
    e.stopPropagation()
  }
  // A right-click menu takes the focus away for a while.
  $effect(() => void (menu.items || input?.focus()))
  function focus(el: HTMLInputElement) {
    el.focus()
    el.setSelectionRange(el.value.length, el.value.length)
  }
</script>

<div class="find" role="dialog" aria-label={t`Search`}>
  <div class="title"><Icon name="search" /><span class="grow">{t`Search`}</span><button class="x" aria-label={t`Close`} onclick={() => shut(true)}><svg class="px" width="8" height="7"><path d="M0 0h2v1h1v1h2V1h1V0h2v1H7v1H6v1H5v1h1v1h1v1h1v1H6V6H5V5H3v1H2v1H0V6h1V5h1V4h1V3H2V2H1V1H0z" /></svg></button></div>
  <div class="row ask"><input bind:this={input} type="text" bind:value={query} oninput={() => ((at = 0), list?.scrollTo(0, 0))} onkeydown={key} {@attach focus}
    aria-label={t`Search`} placeholder={t`Type a program, app or setting`} role="combobox" aria-expanded="true" aria-controls="s95-found" aria-activedescendant={found[at] ? `s95-f${at}` : undefined} autocomplete="off" autocapitalize="off" spellcheck="false" /></div>
  <div class="sunken results" id="s95-found" role="listbox" aria-label={t`Results`} tabindex="-1" bind:this={list} onmousedown={(e) => e.preventDefault()}>
    {#each found as f, i (f.id)}
      <!-- svelte-ignore a11y_click_events_have_key_events -->
      <div id="s95-f{i}" role="option" tabindex="-1" aria-selected={i === at} class={['hit', { sel: i === at, big: i === 0 && query.trim() }]} onpointermove={() => (at = i)} onclick={() => choose(f)}
        oncontextmenu={(e) => (f.pin ? showMenu(e, [{ label: t`Open`, bold: true, run: () => choose(f) }, null, pinItem(f.id)]) : e.preventDefault())}>
        {#if f.app}<AppIcon src={f.app.icon} size={i === 0 && query.trim() ? 32 : 16} />{:else if f.image}<AppIcon src={f.image} size={i === 0 && query.trim() ? 32 : 16} />{:else}<Icon name={f.icon!} size={i === 0 && query.trim() ? 32 : 16} />{/if}
        <span class="grow name">{f.label}</span><span class="kind">{f.kind}</span>
      </div>
    {:else}<p class="none">{t`Nothing found for "${query.trim()}".`}</p>{/each}
  </div>
</div>

<style>
  .find { position: absolute; left: 2px; bottom: calc(var(--taskbar) - 3px); width: min(400px, calc(100% - 4px)); height: min(392px, calc(var(--vh) - var(--taskbar))); padding: 3px; display: flex; flex-direction: column; background: var(--face); box-shadow: var(--window); }
  .title { display: flex; align-items: center; gap: 4px; height: 18px; padding: 0 2px 0 3px; background: var(--title); color: var(--title-text); font-weight: 700; }
  .x, .x:not(:disabled):active { min-width: 0; min-height: 0; width: 16px; height: 14px; padding: 0; }
  .ask { padding: 8px 6px; } .ask input { flex: 1; height: 23px; outline: 0; }
  .results { flex: 1; min-height: 0; overflow: auto; margin: 0 6px 6px; padding: 3px; }
  .hit { display: flex; align-items: center; gap: 8px; min-height: 24px; padding: 3px 6px; }
  .hit.big { min-height: 44px; } .hit.big .name { font-weight: 700; }
  .name { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; } .kind { color: var(--muted); }
  .hit.sel { background: var(--select); color: var(--select-text); } .hit.sel .kind { color: inherit; opacity: .75; }
  .none { padding: 8px; }
</style>
