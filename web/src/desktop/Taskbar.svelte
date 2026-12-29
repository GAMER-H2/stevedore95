<script lang="ts">
  import { t } from '../lib/i18n'
  import { dateText, timeText } from '../lib/clock'
  import { serverTime } from '../lib/time.svelte'
  import { bytes, percent } from '../lib/format'
  import { isAdded, openSettings, pinItem, pinMenu, pins, programs, type Program } from '../lib/programs'
  import { setTilingPref } from '../lib/windows/shortcuts.svelte'
  import Name from '../apps/messages/Name.svelte'
  import { authorOf, chat, colourOf, news, short, show, tray } from '../lib/messages.svelte'
  import { scale } from '../lib/look/scale.svelte'
  import { server } from '../lib/state.svelte'
  import { theme } from '../lib/look/theme.svelte'
  import { checkAll, symbols } from '../lib/updates'
  import { close, focus, minimise, openOnce, showDesktop, wm, type Win } from '../lib/windows/wm.svelte'
  import AppIcon from '../ui/AppIcon.svelte'
  import Icon from '../ui/Icon.svelte'
  import { menu, showMenu } from '../ui/menu.svelte'
  import StartColumns from './StartColumns.svelte'
  import StartList from './StartList.svelte'
  import StartSearch from './StartSearch.svelte'
  import Time from '../ui/Time.svelte'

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
  const inner = new Set(['sharing', 'backups', 'protect', 'storage', 'alerts', 'updater', 'notepad', 'calendar', 'installer', 'viewer', 'mines'])
  const within = (p: Program) => inner.has(p.id) || isAdded(p)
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
    <StartList {within} {pick} {big} bind:more />
  {/if}
  {#if wm.search !== null}<StartSearch />{/if}
  {#if chat.balloon}{const m = $derived(chat.balloon)}
    <div class="balloon"><button class="tool" onclick={() => show(m)}><Name name={t`${authorOf(m)} in #${m.channel}`} colour={colourOf(m)} bot={!!m.agent} /><span class="readable">{short(m).slice(0, 160)}</span></button><button class="mini" aria-label={t`Close`} onclick={() => (chat.balloon = null)}>×</button></div>
  {/if}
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
      <button class={['task', { on: wm.active === w.id && !w.min }]} title={w.title} data-task={w.id} data-spring={wm.active === w.id && !w.min ? undefined : ''} onclick={() => task(w)}
        oncontextmenu={(e) => showMenu(e, [{ label: w.min ? t`Restore` : t`Minimise`, run: () => (w.min ? focus(w) : minimise(w)) }, ...pinTask(w), null, { label: t`Close`, bold: true, run: () => close(w) }])}>
        {#if w.image}<AppIcon src={w.image} size={16} />{:else}<Icon name={w.icon} />{/if}<span>{w.title}</span>
      </button>
    {/each}
  </div>
  {#if s?.alerts}<button class="tool alert" title={s.alerts === 1 ? t`1 thing needs attention` : t`${s.alerts} things need attention`} aria-label={t`Alerts`} onclick={() => openOnce('alerts')}><Icon name="warning" /></button>{/if}
  <div class="notify">
  {#if tray()}<button class={['updates', { news: news() }]} title={news() ? (news() === 1 ? t`1 new message` : t`${news()} new messages`) : t`Messages`} aria-label={t`Messages`} onclick={() => openOnce('messages')} oncontextmenu={(e) => showMenu(e, [{ label: t`Open Messages`, bold: true, run: () => openOnce('messages') }, { label: t`Messages Settings`, run: () => openOnce('messageOptions') }])}><Icon name="messages" />{#if news()}<b>{news() > 99 ? '99+' : news()}</b>{/if}</button><div class="sep"></div>{/if}
  {#if updates}<button class="updates" title={updates.text} aria-label={t`Updates`} onclick={() => openOnce('updater')} oncontextmenu={(e) => showMenu(e, [{ label: t`Open Updater`, bold: true, run: () => openOnce('updater') }, { label: t`Check for Updates Now`, run: checkAll }])}>{#each updates.icons as i (i)}<Icon name={i} />{/each}</button><div class="sep"></div>{/if}
  <button class="tray" onclick={() => openOnce('tasks')} oncontextmenu={(e) => showMenu(e, [{ label: t`Task Manager`, bold: true, run: () => openOnce('tasks') }, { label: t`Show Desktop`, run: showDesktop }])}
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
${t`Server time`}`} onclick={calendar} oncontextmenu={(e) => showMenu(e, [{ label: t`Open Calendar`, bold: true, run: () => openOnce('calendar') }, { label: t`Clock Settings`, run: () => openSettings('desktop', 'clock') }])}>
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
  .updates.news b { min-width: 6px; }
  .balloon { position: absolute; right: 4px; bottom: calc(100% + 6px); max-width: 260px; display: flex; align-items: flex-start; padding: 4px; background: var(--tip); color: var(--tip-text); border: 1px solid var(--tip-line); }
  .balloon .tool, .balloon .tool:not(:disabled):active { flex-direction: column; align-items: flex-start; gap: 3px; padding: 3px 4px; text-align: left; white-space: normal; overflow-wrap: anywhere; box-shadow: none; color: inherit; } .balloon .mini, .balloon .mini:not(:disabled):active { background: none; box-shadow: none; padding: 0 4px; color: inherit; }
  .notify .sep { flex: none; align-self: center; height: 14px; margin: 0; }
  .notify button, .notify button:not(:disabled):active { background: none; }
  .stat { display: flex; align-items: center; gap: 3px; }
  .meter { width: 7px; height: 14px; background: #000; display: flex; align-items: flex-end; box-shadow: var(--thin); padding: 1px; }
  .meter i { width: 100%; background: #00ff00; } .meter.hot i { background: #ff0000; }
  .alert, .alert.tool:not(:disabled):active { width: 23px; height: 22px; min-height: 0; padding: 0; flex: none; }
  :global(.touch) :is(.startbtn, .task, .tray, .notify, .updates), :global(.touch) :is(.tray, .updates):not(:disabled):active { height: 32px; } :global(.touch) .pins button.tool, :global(.touch) .pins button.tool:not(:disabled):active, :global(.touch) .alert.tool, :global(.touch) .alert.tool:not(:disabled):active { width: 34px; height: 32px; }
  .clock { white-space: pre; } .date, .clock { white-space: nowrap; }
  :global(.w760) .name, :global(.w760) .num, :global(.w760) .temp, :global(.w760) .date { display: none; } :global(.w760) .tray { gap: 5px; } :global(.w760) .task span { display: none; } :global(.w760) .task { flex-basis: 26px; }
</style>
