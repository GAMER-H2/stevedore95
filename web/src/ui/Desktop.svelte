<script lang="ts">
  import { locale, t, tr } from '../lib/i18n'
  import { untrack, type Component } from 'svelte'
  import Account from '../apps/Account.svelte'
  import Alerts from '../apps/Alerts.svelte'
  import Backup from '../apps/Backup.svelte'
  import Backups from '../apps/Backups.svelte'
  import Browser from '../apps/Browser.svelte'
  import Calendar from '../apps/Calendar.svelte'
  import Compose from '../apps/Compose.svelte'
  import Explorer from '../apps/Explorer.svelte'
  import Folder from '../apps/Folder.svelte'
  import Format from '../apps/Format.svelte'
  import Gui from '../apps/Gui.svelte'
  import Guis from '../apps/Guis.svelte'
  import Health from '../apps/Health.svelte'
  import Installer from '../apps/Installer.svelte'
  import Job from '../apps/Job.svelte'
  import Mines from '../apps/Mines.svelte'
  import Monitor from '../apps/Monitor.svelte'
  import Mount from '../apps/Mount.svelte'
  import Notepad from '../apps/Notepad.svelte'
  import Pc from '../apps/Pc.svelte'
  import Picker from '../apps/Picker.svelte'
  import Pool from '../apps/Pool.svelte'
  import Program from '../apps/Program.svelte'
  import Properties from '../apps/Properties.svelte'
  import Protect from '../apps/Protect.svelte'
  import Raid from '../apps/Raid.svelte'
  import Replace from '../apps/Replace.svelte'
  import Restore from '../apps/Restore.svelte'
  import Settings from '../apps/Settings.svelte'
  import Setup from '../apps/Setup.svelte'
  import Share from '../apps/Share.svelte'
  import Sharing from '../apps/Sharing.svelte'
  import Tasks from '../apps/Tasks.svelte'
  import Updater from '../apps/Updater.svelte'
  import Viewer from '../apps/Viewer.svelte'
  import { containerMenu, launch } from '../lib/desktop'
  import { showError } from '../lib/dialogs.svelte'
  import { layout, type Cell } from '../lib/format'
  import { start as startGui } from '../lib/gui.svelte'
  import { isAdmin, session } from '../lib/session.svelte'
  import { loadDesktop, poll, refreshApps, refreshStats, savePositions, server } from '../lib/state.svelte'
  import type { Container } from '../lib/types'
  import { play, preload } from '../lib/sounds.svelte'
  import { d, scale } from '../lib/scale.svelte'
  import { restore, speak } from '../lib/reload'
  import { onKey } from '../lib/shortcuts.svelte'
  import { keepInside, open, openOnce, setTiling, tileOf, wm, type AppName } from '../lib/wm.svelte'
  import AppIcon from './AppIcon.svelte'
  import Background from './Background.svelte'
  import ContextMenu from './ContextMenu.svelte'
  import Icon from './Icon.svelte'
  import type { IconName } from './icons'
  import { showMenu } from './menu.svelte'
  import Taskbar from './Taskbar.svelte'
  import Window from './Window.svelte'

  const apps: Record<Exclude<AppName, 'terminal'>, Component<any>> = {
    explorer: Explorer, settings: Settings, browser: Browser, notepad: Notepad, viewer: Viewer, properties: Properties,
    compose: Compose, monitor: Monitor, job: Job, format: Format, mount: Mount, pool: Pool, health: Health, tasks: Tasks, account: Account, picker: Picker, mines: Mines,
    folder: Folder, sharing: Sharing, share: Share, backups: Backups, backup: Backup, restore: Restore, pc: Pc, protect: Protect, raid: Raid, replace: Replace, setup: Setup, alerts: Alerts, updater: Updater, calendar: Calendar, installer: Installer, program: Program, gui: Gui, guis: Guis,
  }
  // xterm is large, so it only loads with the first terminal.
  const terminal = () => import('../apps/Terminal.svelte')

  const CW = $derived(d(82)), CH = $derived(d(84))
  const width = $derived(scale.w)
  const height = $derived(scale.h)
  let selected = $state('')
  let drag = $state<{ id: string; dx: number; dy: number } | null>(null)

  type Item = { id: string; label: string; icon?: IconName; container?: Container; run: () => unknown }
  const items = $derived<Item[]>([
    { id: 'sys:computer', label: t`My Computer`, icon: 'computer', run: () => open('explorer') },
    ...(isAdmin() ? [{ id: 'sys:ie', label: t`Internet Explorer`, icon: 'ie' as const, run: () => openOnce('browser') }] : []),
    ...server.containers
      .filter((c) => !c.hidden && !(server.settings?.hideNonWeb && !c.web))
      .map((c) => ({ id: 'c:' + c.name, label: c.title, container: c, run: () => launch(c) })),
  ])
  /** Nothing of the desktop can be seen, so its animations can rest. */
  const covered = $derived(wm.windows.some((w) => !w.min && (w.max || tileOf(w))))
  /** A shutdown planned with a delay, for example "sudo shutdown -r +10". */
  const planned = $derived.by(() => {
    const s = server.stats
    if (!s?.power.at) return ''
    const at = new Date(s.power.at + s.offset * 1000).toLocaleTimeString(locale, { timeZone: 'UTC', hour: '2-digit', minute: '2-digit', hour12: !(server.settings?.clock24 ?? true) })
    return `${s.power.action === 'reboot' ? t`The server will restart at ${at}.` : t`The server will shut down at ${at}.`} ${t`Save your work. To stop it, run "sudo shutdown -c" in a terminal.`}`
  })
  const cols = $derived(Math.max(1, Math.floor(width / CW)))
  const rows = $derived(Math.max(1, Math.floor((height - d(30)) / CH)))
  const cells = $derived(layout(items.map((i) => i.id), server.positions, cols, rows))

  function press(e: PointerEvent, item: Item) {
    selected = item.id
    if (e.button !== 0) return
    const el = e.currentTarget as HTMLElement
    const { clientX: sx, clientY: sy } = e
    const from = cells[item.id]!
    el.setPointerCapture(e.pointerId)
    const move = (m: PointerEvent) => {
      const dx = (m.clientX - sx) / scale.z, dy = (m.clientY - sy) / scale.z
      if (drag || Math.hypot(dx, dy) > 5) drag = { id: item.id, dx, dy }
    }
    const stop = (up: PointerEvent) => {
      el.removeEventListener('pointermove', move)
      el.removeEventListener('pointerup', stop)
      el.removeEventListener('pointercancel', stop)
      const moved = drag
      drag = null
      if (up.type === 'pointercancel') return
      if (moved) drop(item.id, [from[0] + Math.round(moved.dx / CW), from[1] + Math.round(moved.dy / CH)])
      else if (up.pointerType === 'touch') item.run() // no double-tap on touch screens
    }
    el.addEventListener('pointermove', move)
    el.addEventListener('pointerup', stop)
    el.addEventListener('pointercancel', stop)
  }

  function drop(id: string, to: Cell) {
    const target: Cell = [Math.max(0, Math.min(cols - 1, to[0])), Math.max(0, Math.min(rows - 1, to[1]))]
    const next = { ...server.positions, ...cells }
    const other = Object.keys(cells).find((k) => k !== id && cells[k]!.join() === target.join())
    if (other) next[other] = cells[id]! // swap places
    next[id] = target
    savePositions(next).catch(showError)
  }

  function keys(e: KeyboardEvent, item: Item) {
    if (e.key === 'Enter') item.run()
  }

  const desktopMenu = (e: MouseEvent) =>
    showMenu(e, [
      { label: t`Arrange Icons`, run: () => savePositions({}).catch(showError) },
      { label: t`Refresh`, run: () => refreshApps().catch(showError) },
      null,
      { label: t`Task Manager`, run: () => openOnce('tasks') },
      { label: t`Add New App...`, disabled: !isAdmin(), run: () => openOnce('browser') },
      { label: t`Properties`, run: () => openOnce('settings') },
    ])

  $effect(() => {
    wm.area = { x: 0, y: 0, w: width, h: height - d(30) }
    untrack(keepInside)
  })
  let k = scale.k
  $effect(() => {
    const to = scale.k, from = k
    void scale.line
    k = to
    untrack(() => keepInside(to / from))
  })
  $effect(() => {
    const on = !!server.settings?.tiling
    untrack(() => setTiling(on))
  })
  let alerts = 0
  $effect(() => {
    const n = server.stats?.alerts ?? 0
    if (n > alerts) play('warning')
    alerts = n
  })
  $effect(() => preload(server.settings?.sounds ?? null))
  $effect(() => {
    // Capturing, so shortcuts also work inside the terminal.
    addEventListener('keydown', onKey, true)
    return () => removeEventListener('keydown', onKey, true)
  })
  $effect(() => {
    // The mouse's back and forward buttons would leave the page. They belong to the window under the pointer.
    const side = (e: MouseEvent) => {
      if (e.button !== 3 && e.button !== 4) return
      e.preventDefault()
      if (e.type !== 'mouseup') return
      const id = Number((e.target as Element).closest<HTMLElement>('[data-win]')?.dataset.win)
      wm.windows.find((w) => w.id === id)?.nav?.(e.button === 3)
    }
    for (const type of ['mousedown', 'mouseup', 'auxclick'] as const) addEventListener(type, side, true)
    return () => (['mousedown', 'mouseup', 'auxclick'] as const).forEach((type) => removeEventListener(type, side, true))
  })
  $effect(() => {
    let stopGui = () => {}, left = false
    loadDesktop().then(() => {
      if (left || speak(server.settings!.language)) return
      restore()
      stopGui = startGui() // after the windows from before are back
      if (session.fresh) play('startup')
      session.fresh = false
    }, showError)
    const a = poll(refreshApps, 5000), b = poll(refreshStats, 2000)
    return () => ((left = true), stopGui(), a(), b())
  })
</script>

<!-- svelte-ignore a11y_no_static_element_interactions -->
<div class="desktop pattern-{server.settings?.pattern ?? 'none'}" style:background-color={server.settings?.background}
  onpointerdown={(e) => e.target === e.currentTarget && ((selected = ''), (wm.active = 0))}
  oncontextmenu={(e) => (e.target === e.currentTarget ? desktopMenu(e) : e.preventDefault())}>
  {#if server.settings}<Background look={server.settings} w={wm.area.w} h={wm.area.h} {covered} />{/if}
  {#each items as item (item.id)}
    {const cell = $derived(cells[item.id]!)}
    {const c = $derived(item.container)}
    <button class={['icon', { sel: selected === item.id, off: c && c.state !== 'running' }]}
      style:left="{cell[0] * CW + (drag?.id === item.id ? drag.dx : 0)}px" style:top="{cell[1] * CH + (drag?.id === item.id ? drag.dy : 0)}px"
      style:z-index={drag?.id === item.id ? 1 : 0}
      title={c ? `${c.title}\n${c.status}${c.update ? t`\nUpdate available` : ''}` : item.label}
      onpointerdown={(e) => press(e, item)} ondblclick={item.run} onkeydown={(e) => keys(e, item)} onfocus={() => (selected = item.id)}
      oncontextmenu={(e) => (c ? showMenu(e, containerMenu(c)) : showMenu(e, [{ label: t`Open`, bold: true, run: item.run }]))}>
      <span class="pic">
        {#if c}
          <AppIcon src={c.icon} />
          {#if c.web}<span class="arrow"><Icon name="link" size={32} /></span>{/if}
          {#if c.state === 'running' && c.health === 'unhealthy'}<span class="badge"><Icon name="warning" size={16} /></span>
          {:else if c.state !== 'running'}<span class="badge stop"></span>
          {/if}
        {:else}<Icon name={item.icon!} size={32} />{/if}
      </span>
      <span class="label">{item.label}</span>
    </button>
  {/each}
  {#if server.appsError}
    <div class="notice"><Icon name="warning" /> {tr(server.appsError)}</div>
  {/if}

  <div class="windows">
    {#each wm.windows as win (win.id)}
      {#if win.app === 'terminal'}
        {#await terminal() then m}<Window {win} content={m.default} />{/await}
      {:else}
        <Window {win} content={apps[win.app]} />
      {/if}
    {/each}
    {#if wm.ghost}<div class="ghost" style:left="{wm.ghost.x}px" style:top="{wm.ghost.y}px" style:width="{wm.ghost.w}px" style:height="{wm.ghost.h}px"></div>{/if}
  </div>
</div>
<Taskbar />
<ContextMenu />
{#if !session.online || server.stats?.power.action === 'service'}
  <div class="offline"><Icon name="warning" /> {server.stats?.power.action === 'service' ? t`Stevedore95 is restarting. Your apps keep running...` : t`Connection to the server lost. Trying again...`}</div>
{:else if planned}
  <div class="offline"><Icon name="warning" /> {planned}</div>
{/if}

<style>
  .desktop { position: absolute; inset: 0 0 var(--taskbar); overflow: hidden; }
  .windows { position: absolute; inset: 0; pointer-events: none; z-index: 2; }
  .windows > :global(.window) { pointer-events: auto; }
  .ghost { position: absolute; z-index: 4000000; pointer-events: none; padding: 4px; background: repeating-conic-gradient(#000 0 25%, #fff 0 50%) 0 0 / 2px 2px; mask: linear-gradient(#000 0 0) content-box exclude, linear-gradient(#000 0 0); }
  .icon, .icon:not(:disabled):active { position: absolute; width: 82px; min-width: 0; height: 84px; padding: 8px 4px 0; flex-direction: column; justify-content: flex-start; gap: 5px; background: none; box-shadow: none; color: #fff; touch-action: none; }
  .icon:focus-visible { outline: 0; }
  .pic { position: relative; width: 32px; height: 32px; }
  .label { max-width: 100%; padding: 1px 3px; white-space: normal; overflow-wrap: anywhere; display: -webkit-box; -webkit-line-clamp: 2; line-clamp: 2; -webkit-box-orient: vertical; overflow: hidden; }
  .sel .label { background: var(--select); outline: 1px dotted #ff0; outline-offset: -1px; }
  .sel .pic :global(img), .sel .pic > :global(svg) { filter: brightness(.7) sepia(1) hue-rotate(190deg) saturate(3); }
  .off .pic :global(img), .off .pic > :global(svg) { filter: grayscale(1); opacity: .65; }
  .arrow { position: absolute; left: 0; bottom: 0; line-height: 0; }
  .badge { position: absolute; right: -5px; bottom: -3px; line-height: 0; }
  .stop { width: 9px; height: 9px; background: #c00000; border: 1px solid #fff; }
  .notice { position: absolute; right: 10px; bottom: 10px; max-width: 340px; padding: 6px 8px; background: var(--tip); border: 1px solid #000; }
  .offline { position: fixed; top: 10px; left: 50%; translate: -50%; z-index: 95000; padding: 6px 10px; background: var(--tip); border: 1px solid #000; }
</style>
