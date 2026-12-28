<script lang="ts">
  import { t } from '../lib/i18n'
  import { launch } from '../lib/actions'
  import { dateText, timeText } from '../lib/clock'
  import { serverTime } from '../lib/time.svelte'
  import { bytes, percent } from '../lib/format'
  import { logoff, shutdown } from '../lib/power'
  import { isAdded, openSettings, pinItem, pinMenu, pins, programs, type Program } from '../lib/programs'
  import { isAdmin, session } from '../lib/session.svelte'
  import { setTilingPref } from '../lib/shortcuts.svelte'
  import { scale } from '../lib/scale.svelte'
  import { server } from '../lib/state.svelte'
  import { theme } from '../lib/theme.svelte'
  import { check, symbols } from '../lib/updates'
  import { close, focus, minimise, openOnce, showDesktop, wm, type Win } from '../lib/wm.svelte'
  import AppIcon from './AppIcon.svelte'
  import Icon from './Icon.svelte'
  import { menu, showMenu } from './menu.svelte'
  import StartColumns from './StartColumns.svelte'
  import StartSearch from './StartSearch.svelte'
  import Time from './Time.svelte'
  import Wordmark from './Wordmark.svelte'

  let more = $state(false)
  let bar = $state<HTMLElement>()
  const s = $derived(server.stats)
  const clock = $derived(timeText(serverTime(), server.settings?.clockSeconds ?? false, server.settings?.clock24 ?? true))
  const day = $derived(dateText(serverTime(), 'full'))
  const shownDate = $derived(dateText(serverTime(), server.settings?.clockDate ?? 'none'))
  const cpu = $derived(Math.round(s?.cpu ?? 0))
  const ram = $derived(percent(s?.memUsed ?? 0, s?.memTotal ?? 0))
  const disk = $derived(percent(s?.diskUsed ?? 0, s?.diskTotal ?? 0))

  const updates = $derived(s?.updates && symbols(s.updates, server.stacks.filter((a) => a.update).length))

  /** Programs in the submenu, so that the Start menu stays short. */
  const inner = new Set(['sharing', 'backups', 'protect', 'setup', 'alerts', 'updater', 'notepad', 'calendar', 'installer', 'guis', 'mines'])
  const within = (p: Program) => inner.has(p.id) || isAdded(p)
  const entries = $derived<(Program | null)[]>([
    ...programs().filter((p) => !within(p)),
    null,
    { id: '', label: t`Search...`, icon: 'search', run: () => (wm.search = '') },
    { id: '', label: t`Log Off ${session.user?.name ?? ''}...`, icon: 'logoff', run: logoff },
    ...(isAdmin() ? [{ id: '', label: t`Shut Down...`, icon: 'shutdown' as const, run: shutdown }] : []),
  ])
  /** The clock opens the calendar, and closes it again. */
  function calendar() {
    const w = wm.windows.find((w) => w.app === 'calendar')
    if (w && !w.min && wm.active === w.id) close(w)
    else openOnce('calendar')
  }
  function pick(run: () => unknown) {
    wm.start = more = false
    run()
  }
  const task = (w: Win) => (wm.active === w.id && !w.min ? minimise(w) : focus(w))
  function outside(e: PointerEvent) {
    if (menu.items || bar?.contains(e.target as Node)) return
    wm.start = more = false
    wm.search = null
  }
  /** Typing while the Start menu is open searches, wherever the keyboard focus is. */
  function typed(e: KeyboardEvent) {
    if (!wm.start || e.isComposing || e.ctrlKey || e.altKey || e.metaKey || [...e.key].length !== 1 || e.key === ' ') return
    e.preventDefault()
    e.stopPropagation()
    wm.start = more = false
    wm.search = e.key
  }
  /** The program a window belongs to, if it can be pinned. */
  const programOf = (w: Win) => (w.app === 'program' || w.props.kind === 'program' ? 'p:' + w.props.id : w.app === 'terminal' ? (w.props.kind === 'host' ? 'terminal' : '') : w.app === 'explorer' ? 'computer' : w.app === 'browser' ? 'ie' : w.app)
  /** The Start menu has large icons, if there is room. */
  const big = $derived(scale.h / scale.k > 450 ? 32 : 16)
  /** A long list grows upwards, or its end would be below the screen. */
  function rise(el: HTMLElement) {
    if (el.offsetHeight > el.parentElement!.offsetHeight) Object.assign(el.style, { top: 'auto', bottom: '0' })
  }
  const pinTask = (w: Win) => (programs().some((p) => p.id === programOf(w)) ? [pinItem(programOf(w))] : [])
  const start = () => {
    wm.search = null
    wm.start = !wm.start
    more = false
  }
</script>

<svelte:window onpointerdown={outside} onkeydowncapture={typed} onkeydown={(e) => e.key === 'Escape' && (wm.start = more = false)} />

<footer class="taskbar" bind:this={bar}>
  {#if wm.start && theme.startMenu !== '95'}<StartColumns {within} {pick} {big} bind:more />
  {:else if wm.start}
    <nav class="start panel">
      <div class="side"><div class="word"><Wordmark /></div><Icon name="logo" /></div>
      <div class="entries">
        <button class={{ open: more }} aria-expanded={more} onclick={(e) => (more = (e as unknown as PointerEvent).pointerType === 'mouse' || !more)} onpointerenter={(e) => e.pointerType === 'mouse' && (more = true)}>
          <Icon name="programs" size={big} /><span class="grow">{t`Programs`}</span><svg class="px" width="4" height="7"><path d="M0 0h1v1h1v1h1v1h1v1H3v1H2v1H1v1H0z" fill="currentColor" /></svg>
        </button>
        {#each entries as e, i (i)}
          {#if e}<button onclick={() => pick(e.run)} onpointerenter={(ev) => ev.pointerType === 'mouse' && (more = false)} oncontextmenu={(ev) => (e.id ? showMenu(ev, [{ label: t`Open`, bold: true, run: () => pick(e.run) }, null, pinItem(e.id)]) : ev.preventDefault())}><Icon name={e.icon} size={big} />{e.label}</button>{:else}<hr />{/if}
        {/each}
      </div>
      {#if more}
        <div class="programs panel" {@attach rise}>
          {#each programs().filter(within) as p (p.id)}
            <button onclick={() => pick(p.run)} oncontextmenu={(e) => showMenu(e, [{ label: t`Open`, bold: true, run: () => pick(p.run) }, null, pinItem(p.id)])}>{#if p.image}<AppIcon src={p.image} size={16} />{:else}<Icon name={p.icon} />{/if}{p.label}</button>
          {/each}<hr />
          {#each server.containers.filter((c) => c.web) as c (c.id)}
            <button class={{ dim: c.state !== 'running' }} onclick={() => pick(() => launch(c))}><AppIcon src={c.icon} size={16} />{c.title}</button>
          {:else}<button disabled>{t`(No apps yet)`}</button>{/each}
          {#if isAdmin()}<hr />
          <button onclick={() => pick(() => openSettings(t`Apps`))}><Icon name="programs" />{t`Add/Remove Programs`}</button>{/if}
        </div>
      {/if}
    </nav>
  {/if}
  {#if wm.search !== null}<StartSearch />{/if}
  <button class={['startbtn', { on: wm.start }]} aria-expanded={wm.start} onclick={start}><Icon name="logo" /><b>{t`#taskbar Start`}</b></button>
  <div class="sep"></div>
  {#if pins().length}
    <div class="pins" role="toolbar" aria-label={t`Pinned programs`}>
      {#each pins() as p (p.id)}<button class="tool" title={p.label} aria-label={p.label} onclick={p.run} oncontextmenu={(e) => showMenu(e, pinMenu(p))}>{#if p.image}<AppIcon src={p.image} size={16} />{:else}<Icon name={p.icon} />{/if}</button>{/each}
    </div>
    <div class="sep"></div>
  {/if}
  <!-- svelte-ignore a11y_no_static_element_interactions -->
  <div class="tasks" oncontextmenu={(e) => e.target === e.currentTarget && showMenu(e, [{ label: t`Show Desktop`, run: showDesktop }, { label: server.settings?.tiling ? t`Turn Off Auto Tiling` : t`Tile Windows Automatically`, run: () => setTilingPref(!server.settings?.tiling) }, null, { label: t`Task Manager`, run: () => openOnce('tasks') }])}>
    {#each wm.windows as w (w.id)}
      <button class={['task', { on: wm.active === w.id && !w.min }]} title={w.title} data-spring={wm.active === w.id && !w.min ? undefined : ''} onclick={() => task(w)}
        oncontextmenu={(e) => showMenu(e, [{ label: w.min ? t`Restore` : t`Minimise`, run: () => (w.min ? focus(w) : minimise(w)) }, ...pinTask(w), null, { label: t`Close`, bold: true, run: () => close(w) }])}>
        {#if w.image}<AppIcon src={w.image} size={16} />{:else}<Icon name={w.icon} />{/if}<span>{w.title}</span>
      </button>
    {/each}
  </div>
  {#if s?.alerts}<button class="tool alert" title={s.alerts === 1 ? t`1 thing needs attention` : t`${s.alerts} things need attention`} aria-label={t`Alerts`} onclick={() => openOnce('alerts')}><Icon name="warning" /></button>{/if}
  <div class="notify">
  {#if updates}<button class="updates" title={updates.text} aria-label={t`Updates`} onclick={() => openOnce('updater')} oncontextmenu={(e) => showMenu(e, [{ label: t`Open Updater`, bold: true, run: () => openOnce('updater') }, { label: t`Check for Updates Now`, run: () => (check('release'), check('apps'), check('packages')) }])}>{#each updates.icons as i (i)}<Icon name={i} />{/each}</button><div class="sep"></div>{/if}
  <button class="tray" onclick={() => openOnce('monitor')} oncontextmenu={(e) => showMenu(e, [{ label: t`System Monitor`, bold: true, run: () => openOnce('monitor') }, { label: t`Task Manager`, run: () => openOnce('tasks') }, { label: t`Show Desktop`, run: showDesktop }])}
    title={s ? t`CPU ${cpu}%\nMemory ${bytes(s.memUsed)} of ${bytes(s.memTotal)}\nSystem disk ${bytes(s.diskUsed)} of ${bytes(s.diskTotal)}\nDown ${bytes(s.down)}/s, up ${bytes(s.up)}/s` : ''}>
    {#if s}
      {#each [[t`CPU`, cpu], [t`RAM`, ram], [t`HDD`, disk]] as [name, value] (name)}
        <span class="stat"><span class="name">{name}</span><span class={['meter', { hot: Number(value) >= 90 }]}><i style:height="{value}%"></i></span><span class="num fixed" data-room="100%">{value}%</span></span>
      {/each}
      {#if s.temp}<span class="temp fixed" data-room="00°C">{Math.round(s.temp)}°C</span>{/if}
    {/if}
  </button>
  <div class="sep"></div>
  <button class="tray when" title={`${day}
${t`Server time`}`} onclick={calendar} oncontextmenu={(e) => showMenu(e, [{ label: t`Open Calendar`, bold: true, run: () => openOnce('calendar') }, { label: t`Clock Settings`, run: () => openSettings(t`Display`) }])}>
    {#if shownDate}<span class="date">{shownDate}</span>{/if}
    <span class="clock"><Time text={clock} /></span>
  </button>
  </div>
</footer>

<style>
  footer { position: absolute; inset: auto 0 0; height: var(--taskbar); z-index: 80000; display: flex; align-items: center; gap: 3px; padding: 4px 3px 2px; background: var(--face); box-shadow: inset 0 1px var(--light), inset 0 2px var(--hi); }
  .startbtn { min-width: 0; padding: 2px 6px 2px 4px; height: 22px; }
  .startbtn.on { padding: 3px calc(6px - 1px) 1px calc(4px + 1px); }
  .pins { display: flex; flex: none; } .pins button.tool, .pins button.tool:not(:disabled):active { width: 23px; height: 22px; min-height: 0; padding: 0; }
  .tasks { align-self: stretch; align-items: center; flex: 1; min-width: 0; display: flex; gap: 3px; }
  .task { flex: 0 1 160px; min-width: 24px; justify-content: flex-start; padding: 2px 5px; height: 22px; overflow: hidden; }
  .task.on { font-weight: 700; padding: 3px calc(5px - 1px) 1px calc(5px + 1px); background: repeating-conic-gradient(var(--hi) 0 25%, var(--face) 0 50%) 0 0 / 2px 2px; }
  .task span { overflow: hidden; text-overflow: ellipsis; }
  .tray, .tray:not(:disabled):active { min-width: 0; height: 22px; padding: 0 8px 0 5px; gap: 9px; box-shadow: none; }
  .notify { display: flex; flex: none; height: 22px; box-shadow: var(--thin); }
  .updates, .updates:not(:disabled):active { min-width: 0; height: 22px; min-height: 0; padding: 0 5px 0 6px; gap: 3px; box-shadow: none; }
  .notify .sep { flex: none; align-self: center; height: 14px; margin: 0; }
  .notify button, .notify button:not(:disabled):active { background: none; }
  .stat { display: flex; align-items: center; gap: 3px; }
  .meter { width: 7px; height: 14px; background: #000; display: flex; align-items: flex-end; box-shadow: var(--thin); padding: 1px; }
  .meter i { width: 100%; background: #00ff00; } .meter.hot i { background: #ff0000; }
  .alert, .alert.tool:not(:disabled):active { width: 23px; height: 22px; min-height: 0; padding: 0; flex: none; }
  .clock { white-space: pre; } .date, .clock { white-space: nowrap; }
  .start { position: absolute; width: max-content; min-width: 208px; max-width: calc(100% - 4px); left: 2px; bottom: calc(var(--taskbar) - 3px); display: flex; padding: 3px; box-shadow: var(--window); }
  .side { width: 22px; display: flex; flex-direction: column; align-items: center; justify-content: flex-end; gap: 6px; padding-bottom: 4px; background: linear-gradient(#000080, #1084d0); color: #c0c0c0; }
  /* Turned to read upwards: the box is as high as the lettering is long. */
  .word { position: relative; width: 16px; height: 123px; } .word :global(.wordmark) { position: absolute; left: 0; bottom: 0; width: 123px; height: 16px; transform-origin: 0 100%; transform: translateX(16px) rotate(-90deg); } .word :global(.n95) { fill: #fff; }
  .entries { flex: 1; min-width: 0; display: flex; flex-direction: column; }
  .entries button { overflow: hidden; }
  .entries button, .programs button { width: 100%; justify-content: flex-start; text-align: left; background: none; box-shadow: none; outline: 0; min-height: 36px; padding: 2px 10px 2px 6px; gap: 9px; }
  :global(.h450) .entries button { min-height: 22px; }
  .programs button { min-height: 22px; padding: 3px 18px 3px 6px; }
  .entries button:hover, .entries button:focus-visible, .entries button.open, .programs button:hover:not(:disabled), .programs button:focus-visible { background: var(--select); color: var(--select-text); }
  .programs { position: absolute; left: calc(100% - 4px); top: 0; min-width: 160px; padding: 3px; box-shadow: var(--window); max-height: calc(var(--vh) - 60px); overflow-y: auto; }
  :global(.w760) .name, :global(.w760) .num, :global(.w760) .temp, :global(.w760) .date { display: none; } :global(.w760) .tray { gap: 5px; } :global(.w760) .task span { display: none; } :global(.w760) .task { flex-basis: 26px; }
  :global(.w420) .programs { left: 60px; }
</style>
