<script lang="ts">
  import { post, setToken } from '../lib/api'
  import { launch } from '../lib/actions'
  import { choose, showError } from '../lib/dialogs.svelte'
  import { bytes, percent } from '../lib/format'
  import { isAdmin, session } from '../lib/session.svelte'
  import { setTilingPref } from '../lib/shortcuts.svelte'
  import { server } from '../lib/state.svelte'
  import { close, focus, minimise, open, openOnce, showDesktop, wm, type Win } from '../lib/wm.svelte'
  import AppIcon from './AppIcon.svelte'
  import Icon from './Icon.svelte'
  import type { IconName } from './icons'
  import { showMenu } from './menu.svelte'

  let now = $state(Date.now())
  let programs = $state(false)
  let bar = $state<HTMLElement>()
  $effect(() => {
    const t = setInterval(() => (now = Date.now()), 1000)
    return () => clearInterval(t)
  })
  const s = $derived(server.stats)
  // Shift into the server's zone, then print as UTC: this is the server's clock, not the browser's.
  const serverTime = $derived(new Date(now + server.skew + (s?.offset ?? 0) * 1000))
  const clock = $derived(serverTime.toLocaleTimeString([], { timeZone: 'UTC', hour: '2-digit', minute: '2-digit', hour12: !(server.settings?.clock24 ?? true) }))
  const day = $derived(serverTime.toLocaleDateString([], { timeZone: 'UTC', dateStyle: 'full' }))
  const cpu = $derived(Math.round(s?.cpu ?? 0))
  const ram = $derived(percent(s?.memUsed ?? 0, s?.memTotal ?? 0))
  const disk = $derived(percent(s?.diskUsed ?? 0, s?.diskTotal ?? 0))

  const entries = $derived<({ label: string; icon: IconName; run: () => unknown } | null)[]>([
    ...(isAdmin() ? [
      { label: 'Internet Explorer', icon: 'ie' as const, run: () => openOnce('browser') },
      { label: 'File Explorer', icon: 'folder' as const, run: () => open('explorer', { path: '/' }, { title: '/', icon: 'folder' }) },
    ] : []),
    { label: 'My Computer', icon: 'computer', run: () => open('explorer') },
    ...(isAdmin() ? [{ label: 'Terminal', icon: 'terminal' as const, run: () => open('terminal', { kind: 'host' }) }] : []),
    { label: 'Task Manager', icon: 'tasks', run: () => openOnce('tasks') },
    { label: 'System Monitor', icon: 'monitor', run: () => openOnce('monitor') },
    { label: 'Settings', icon: 'settings', run: () => openOnce('settings') },
    null,
    { label: `Log Off ${session.user?.name ?? ''}...`, icon: 'logoff', run: logoff },
    ...(isAdmin() ? [{ label: 'Shut Down...', icon: 'shutdown' as const, run: shutdown }] : []),
  ])
  function pick(run: () => unknown) {
    wm.start = programs = false
    run()
  }
  async function logoff() {
    await post('/logout').catch(() => {})
    setToken('')
    wm.windows = []
    wm.tree = null
    server.settings = null
    session.loggedIn = false
    session.user = null
  }
  async function shutdown() {
    const b = await choose('This affects the whole server, and every app running on it.', 'Shut Down Server', ['Restart', 'Shut down', 'Cancel'], 'shutdown')
    if (b !== 'Restart' && b !== 'Shut down') return
    const action = b === 'Restart' ? 'reboot' : 'poweroff'
    await post('/power', { action }).then(() => (session.leaving = action), showError)
  }
  const task = (w: Win) => (wm.active === w.id && !w.min ? minimise(w) : focus(w))
  const outside = (e: PointerEvent) => wm.start && !bar?.contains(e.target as Node) && (wm.start = programs = false)
</script>

<svelte:window onpointerdown={outside} onkeydown={(e) => e.key === 'Escape' && (wm.start = programs = false)} />

<footer bind:this={bar}>
  {#if wm.start}
    <nav class="start panel">
      <div class="side"><span><b>Stevedore</b>95</span></div>
      <div class="entries">
        <button class={{ open: programs }} aria-expanded={programs} onclick={() => (programs = !programs)} onpointerenter={(e) => e.pointerType === 'mouse' && (programs = true)}>
          <Icon name="programs" size={24} /><span class="grow">Programs</span><svg width="4" height="7"><path d="M0 0l4 3.5L0 7z" fill="currentColor" /></svg>
        </button>
        {#each entries as e, i (i)}
          {#if e}<button onclick={() => pick(e.run)} onpointerenter={(ev) => ev.pointerType === 'mouse' && (programs = false)}><Icon name={e.icon} size={24} />{e.label}</button>{:else}<hr />{/if}
        {/each}
      </div>
      {#if programs}
        <div class="programs panel">
          <button onclick={() => pick(() => open('mines'))}><Icon name="mines" />Minesweeper</button><hr />
          {#each server.containers.filter((c) => c.web) as c (c.id)}
            <button class={{ dim: c.state !== 'running' }} onclick={() => pick(() => launch(c))}><AppIcon src={c.icon} size={16} />{c.title}</button>
          {:else}<button disabled>(No apps yet)</button>{/each}
          {#if isAdmin()}<hr />
          <button onclick={() => pick(() => openOnce('settings', { tab: 'Apps' }))}><Icon name="programs" />Add/Remove Programs</button>{/if}
        </div>
      {/if}
    </nav>
  {/if}
  <button class={['startbtn', { on: wm.start }]} aria-expanded={wm.start} onclick={() => ((wm.start = !wm.start), (programs = false))}><img src="/icon.svg" width="18" height="18" alt="" /><b>Start</b></button>
  <div class="sep"></div>
  <!-- svelte-ignore a11y_no_static_element_interactions -->
  <div class="tasks" oncontextmenu={(e) => e.target === e.currentTarget && showMenu(e, [{ label: 'Show Desktop', run: showDesktop }, { label: server.settings?.tiling ? 'Turn Off Auto Tiling' : 'Tile Windows Automatically', run: () => setTilingPref(!server.settings?.tiling) }, null, { label: 'Task Manager', run: () => openOnce('tasks') }])}>
    {#each wm.windows as w (w.id)}
      <button class={['task', { on: wm.active === w.id && !w.min }]} title={w.title} onclick={() => task(w)}
        oncontextmenu={(e) => showMenu(e, [{ label: w.min ? 'Restore' : 'Minimise', run: () => (w.min ? focus(w) : minimise(w)) }, null, { label: 'Close', bold: true, run: () => close(w) }])}>
        <Icon name={w.icon} /><span>{w.title}</span>
      </button>
    {/each}
  </div>
  <button class="tray" onclick={() => openOnce('monitor')} oncontextmenu={(e) => showMenu(e, [{ label: 'System Monitor', bold: true, run: () => openOnce('monitor') }, { label: 'Task Manager', run: () => openOnce('tasks') }, { label: 'Show Desktop', run: showDesktop }])}
    title={s ? `CPU ${cpu}%\nMemory ${bytes(s.memUsed)} of ${bytes(s.memTotal)}\nSystem disk ${bytes(s.diskUsed)} of ${bytes(s.diskTotal)}\nDown ${bytes(s.down)}/s, up ${bytes(s.up)}/s\n${day} (server time)` : ''}>
    {#if s}
      {#each [['CPU', cpu], ['RAM', ram], ['HDD', disk]] as [name, value] (name)}
        <span class="stat"><span class="name">{name}</span><span class={['meter', { hot: Number(value) >= 90 }]}><i style:height="{value}%"></i></span><span class="num">{value}%</span></span>
      {/each}
      {#if s.temp}<span class="temp">{Math.round(s.temp)}°C</span>{/if}
    {/if}
    <span class="clock">{clock}</span>
  </button>
</footer>

<style>
  footer { position: fixed; inset: auto 0 0; height: var(--taskbar); z-index: 80000; display: flex; align-items: center; gap: 3px; padding: 4px 3px 2px; background: var(--face); box-shadow: inset 0 1px var(--light), inset 0 2px var(--hi); }
  .startbtn { min-width: 0; padding: 2px 6px 2px 4px; height: 22px; }
  .startbtn.on { padding: 3px 5px 1px 5px; }
  .tasks { align-self: stretch; align-items: center; flex: 1; min-width: 0; display: flex; gap: 3px; }
  .task { flex: 0 1 160px; min-width: 24px; justify-content: flex-start; padding: 2px 5px; height: 22px; overflow: hidden; }
  .task.on { font-weight: 700; padding: 3px 4px 1px 6px; background: repeating-conic-gradient(#fff 0 25%, #c0c0c0 0 50%) 0 0 / 2px 2px; }
  .task span { overflow: hidden; text-overflow: ellipsis; }
  .tray, .tray:not(:disabled):active { min-width: 0; height: 22px; padding: 0 8px; gap: 9px; box-shadow: var(--thin); }
  .stat { display: flex; align-items: center; gap: 3px; }
  .num { min-width: 25px; text-align: left; }
  .meter { width: 7px; height: 14px; background: #000; display: flex; align-items: flex-end; box-shadow: var(--thin); padding: 1px; }
  .meter i { width: 100%; background: #00ff00; } .meter.hot i { background: #ff0000; }
  .clock { min-width: 30px; text-align: right; }
  .start { position: absolute; width: 208px; left: 2px; bottom: calc(var(--taskbar) - 3px); display: flex; padding: 3px; box-shadow: var(--window); }
  .side { width: 22px; background: linear-gradient(#000080, #1084d0); position: relative; }
  .side span { position: absolute; left: 2px; bottom: 6px; writing-mode: vertical-rl; rotate: 180deg; color: #fff; font: 17px Arial, sans-serif; letter-spacing: -.5px; }
  .entries { flex: 1; min-width: 0; }
  .entries button { overflow: hidden; }
  .entries button, .programs button { width: 100%; justify-content: flex-start; text-align: left; box-shadow: none; outline: 0; min-height: 32px; padding: 3px 10px 3px 6px; gap: 9px; }
  .programs button { min-height: 22px; padding: 3px 18px 3px 6px; }
  .entries button:hover, .entries button:focus-visible, .entries button.open, .programs button:hover:not(:disabled), .programs button:focus-visible { background: var(--select); color: #fff; }
  .programs { position: absolute; left: calc(100% - 4px); top: 0; min-width: 160px; padding: 3px; box-shadow: var(--window); max-height: calc(100vh - 60px); overflow-y: auto; }
  @media (max-height: 700px) { .programs { top: auto; bottom: 0; } }
  @media (max-width: 760px) { .name, .num, .temp { display: none; } .tray { gap: 4px; } .task span { display: none; } .task { flex-basis: 26px; } }
  @media (max-width: 420px) { .programs { left: 60px; } }
</style>
