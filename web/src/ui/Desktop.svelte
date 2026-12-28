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
  import Welcome from '../apps/Welcome.svelte'
  import { get } from '../lib/api'
  import { containerMenu, launch } from '../lib/desktop'
  import { clipboard } from '../lib/clipboard.svelte'
  import { showError } from '../lib/dialogs.svelte'
  import { arrive, band, drag as files, dragFrom, dragged } from '../lib/drag.svelte'
  import { changes, copy, desk, fileMenu, folderWindow, iconOf, loadDesk, newFolder, openFile, paste, pickUpload, remove, rename, upload, writable } from '../lib/files.svelte'
  import { join, layout, moveIcons, newPlaces, type Cell } from '../lib/format'
  import { start as startGui } from '../lib/gui.svelte'
  import { isAdmin, session } from '../lib/session.svelte'
  import { loadDesktop, poll, refreshApps, refreshStats, savePositions, server } from '../lib/state.svelte'
  import type { Container, FileEntry } from '../lib/types'
  import { dropped } from '../lib/upload'
  import { play, preload } from '../lib/sounds.svelte'
  import { theme, useTheme } from '../lib/theme.svelte'
  import { d, scale } from '../lib/scale.svelte'
  import { restore, speak } from '../lib/reload'
  import { onKey } from '../lib/shortcuts.svelte'
  import { keepInside, open, openOnce, setTiling, tileOf, wm, type AppName } from '../lib/wm.svelte'
  import AppIcon from './AppIcon.svelte'
  import Background from './Background.svelte'
  import ContextMenu from './ContextMenu.svelte'
  import DragGhost from './DragGhost.svelte'
  import Icon from './Icon.svelte'
  import type { IconName } from './icons'
  import { showMenu } from './menu.svelte'
  import Taskbar from './Taskbar.svelte'
  import Window from './Window.svelte'

  const apps: Record<Exclude<AppName, 'terminal'>, Component<any>> = {
    explorer: Explorer, settings: Settings, browser: Browser, notepad: Notepad, viewer: Viewer, properties: Properties,
    compose: Compose, job: Job, format: Format, mount: Mount, pool: Pool, health: Health, tasks: Tasks, account: Account, picker: Picker, mines: Mines,
    folder: Folder, sharing: Sharing, share: Share, backups: Backups, backup: Backup, restore: Restore, pc: Pc, protect: Protect, raid: Raid, replace: Replace, setup: Setup, welcome: Welcome, alerts: Alerts, updater: Updater, calendar: Calendar, installer: Installer, program: Program, gui: Gui, guis: Guis,
  }
  // xterm is large, so it only loads with the first terminal.
  const terminal = () => import('../apps/Terminal.svelte')

  const CW = $derived(d(82)), CH = $derived(d(84))
  const width = $derived(scale.w)
  const height = $derived(scale.h)
  let selected = $state<string[]>([])
  /** Icons on their way to another place on the desktop. */
  let drag = $state<{ ids: string[]; dx: number; dy: number } | null>(null)

  type Item = { id: string; label: string; icon?: IconName; container?: Container; file?: FileEntry; run: () => unknown }
  const items = $derived<Item[]>([
    { id: 'sys:computer', label: t`My Computer`, icon: 'computer', run: () => open('explorer') },
    ...(isAdmin() ? [{ id: 'sys:ie', label: t`Internet Explorer`, icon: 'ie' as const, run: () => openOnce('browser') }] : []),
    ...server.containers
      .filter((c) => !c.hidden && !(server.settings?.hideNonWeb && !c.web))
      .map((c) => ({ id: 'c:' + c.name, label: c.title, container: c, run: () => launch(c) })),
    ...desk.entries.map((e) => ({ id: 'f:' + e.name, label: e.name, icon: iconOf(e), file: e, run: () => (e.dir ? folderWindow(join(desk.path, e.name)) : openFile(desk.path, e, desk.entries)) })),
  ])
  const chosen = $derived(items.filter((i) => i.file && selected.includes(i.id)).map((i) => i.file!))
  /** Nothing of the desktop can be seen, so its animations can rest. */
  const glass = $derived(theme.windows === '7')
  const covered = $derived(wm.windows.some((w) => !w.min && (w.max || tileOf(w))))
  /** A shutdown planned with a delay, for example "sudo shutdown -r +10". */
  const planned = $derived.by(() => {
    const s = server.stats
    if (!s?.power.at) return ''
    const at = new Date(s.power.at + s.offset * 1000).toLocaleTimeString(locale, { timeZone: 'UTC', hour: '2-digit', minute: '2-digit', hour12: !(server.settings?.clock24 ?? true) })
    return `${s.power.action === 'reboot' ? t`The server will restart at ${at}.` : t`The server will shut down at ${at}.`} ${t`Save your work. To stop it, run "sudo shutdown -c" in a terminal.`}`
  })
  const cols = $derived(Math.max(1, Math.floor(width / CW)))
  const rows = $derived(Math.max(1, Math.floor((height - scale.bar) / CH)))
  const cells = $derived(layout(items.map((i) => i.id), server.positions, cols, rows))

  const cellAt = (dx: number, dy: number): Cell => [Math.round(dx / CW), Math.round(dy / CH)]
  function press(e: PointerEvent, item: Item) {
    const more = e.ctrlKey || e.metaKey, mine = selected.includes(item.id)
    if (more && e.button === 0) selected = mine ? selected.filter((x) => x !== item.id) : [...selected, item.id]
    else if (!mine) selected = [item.id]
    const ids = items.filter((i) => i.id === item.id || (mine && selected.includes(i.id))).map((i) => i.id)
    const list = items.filter((i) => i.file && ids.includes(i.id))
    let moved = false
    dragFrom(e, dragged(desk.path, list.map((i) => ({ name: i.label, icon: i.icon! }))), {
      move: (dx, dy, over) => {
        moved = true
        // Files over a folder or a window are drawn there instead (DragGhost.svelte).
        drag = list.length && over !== desk.path ? null : { ids, dx, dy }
      },
      drop: (dx, dy, over, copied) => {
        if (list.length && (over !== desk.path || copied)) return false
        savePositions({ ...server.positions, ...moveIcons(cells, ids, cellAt(dx, dy), cols, rows) }).catch(showError)
        return true
      },
      end: () => {
        drag = null
        if (moved) return
        if (!more && e.button === 0) selected = [item.id]
        if (e.pointerType === 'touch') item.run() // no double-tap on touch screens
      },
    })
  }
  arrive.at = (names, x, y) => savePositions({ ...server.positions, ...cells, ...newPlaces(cells, names.map((n) => 'f:' + n), [Math.floor(x / CW), Math.floor(y / CH)], cols, rows) }).catch(showError)

  async function renameFile(e: FileEntry) {
    const name = await rename(desk.path, e), at = cells['f:' + e.name]
    if (name && at) savePositions({ ...server.positions, ...cells, ['f:' + name]: at }).catch(showError)
  }
  function keys(e: KeyboardEvent, item: Item) {
    const mod = e.ctrlKey || e.metaKey, k = e.key.toLowerCase(), paths = chosen.map((x) => join(desk.path, x.name))
    const act = k === 'enter' ? item.run : mod && k === 'v' ? () => desk.write && paste(desk.path)
      : !chosen.length ? null : mod && k === 'c' ? () => copy(paths, false)
      : !desk.write ? null : mod && k === 'x' ? () => copy(paths, true) : k === 'delete' ? () => remove(desk.path, chosen) : k === 'f2' && chosen.length === 1 ? () => renameFile(chosen[0]!) : null
    if (!act) return
    e.preventDefault()
    act()
  }
  function itemMenu(e: MouseEvent, item: Item) {
    const { container: c, file: f } = item
    if (!selected.includes(item.id)) selected = [item.id]
    if (f) showMenu(e, fileMenu(desk.path, [f, ...chosen.filter((x) => x !== f)], desk.write, { open: item.run, rename: () => renameFile(f) }))
    else showMenu(e, c ? containerMenu(c) : [{ label: t`Open`, bold: true, run: item.run }])
  }

  const desktopMenu = (e: MouseEvent) =>
    showMenu(e, [
      { label: t`Arrange Icons`, run: () => savePositions({}).catch(showError) },
      { label: t`Refresh`, run: () => Promise.all([refreshApps(), loadDesk()]).catch(showError) },
      ...(desk.path ? [
        null,
        { label: t`Paste`, disabled: !desk.write || !clipboard.paths.length, run: () => paste(desk.path) },
        { label: t`Upload files...`, disabled: !desk.write, run: () => pickUpload(desk.path, false) },
        { label: t`Upload folder...`, disabled: !desk.write, run: () => pickUpload(desk.path, true) },
        { label: t`New folder...`, disabled: !desk.write, run: () => newFolder(desk.path) },
        { label: t`New text file...`, disabled: !desk.write, run: () => open('notepad', { dir: desk.path }) },
        { label: t`Open in File Explorer`, run: () => folderWindow(desk.path) },
      ] : []),
      null,
      { label: t`Task Manager`, run: () => openOnce('tasks') },
      { label: t`Add New App...`, disabled: !isAdmin(), run: () => openOnce('browser') },
      { label: t`Properties`, run: () => openOnce('settings') },
    ])

  /** Files from this computer. Windows take their own; nothing may make the browser leave the page. */
  const away = (e: DragEvent) => !!(e.target as Element).closest('[data-win]')
  function fileOver(e: DragEvent) {
    if (e.defaultPrevented || !e.dataTransfer?.types.includes('Files')) return
    e.preventDefault()
    if (away(e) || !desk.write) e.dataTransfer.dropEffect = 'none'
  }
  function fileDrop(e: DragEvent) {
    if (e.defaultPrevented || !e.dataTransfer?.types.includes('Files')) return
    e.preventDefault()
    if (away(e) || !desk.write) return
    const to = (e.target as Element).closest<HTMLElement>('[data-drop]')?.dataset.drop || desk.path
    if (!writable(to)) return
    if (to === desk.path) arrive.at([...e.dataTransfer.files].map((f) => f.name), e.clientX / scale.z, e.clientY / scale.z)
    upload(to, dropped(e.dataTransfer)).catch((err) => showError(err, t`Upload`))
  }

  $effect(() => {
    if (changes.n && untrack(() => changes.dirs.includes(desk.path))) void loadDesk()
  })
  $effect(() => {
    wm.area = { x: 0, y: 0, w: width, h: height - scale.bar }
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
  $effect(() => {
    if (server.settings) useTheme(server.settings.theme)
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
  /** Where the browser's own menu is of use, to copy and paste. */
  const TEXT = 'input:not([type=checkbox]):not([type=radio]):not([type=range]), textarea, .cm-content, .xterm'
  $effect(() => {
    let stopGui = () => {}, left = false
    loadDesktop().then(() => {
      if (left || speak(server.settings!.language)) return
      restore()
      stopGui = startGui() // after the windows from before are back
      if (session.fresh) play('startup')
      // A new server is set up first. Closed, it comes back at the next login.
      if (session.fresh && isAdmin()) get<{ show: boolean }>('/welcome').then((w) => w.show && !left && openOnce('welcome'), () => {})
      session.fresh = false
    }, showError)
    const a = poll(refreshApps, 5000), b = poll(refreshStats, 2000), c = poll(loadDesk, 5000)
    return () => ((left = true), stopGui(), a(), b(), c())
  })
</script>

<!-- svelte-ignore a11y_no_static_element_interactions -->
<!-- With glass, it goes on under the taskbar. -->
<div class={['wall', { under: glass }, `pattern-${server.settings?.pattern ?? 'none'}`]} style:background-color={server.settings?.background}>
  {#if server.settings}<Background look={server.settings} w={wm.area.w} h={glass ? scale.h : wm.area.h} {covered} />{/if}
</div>
<!-- svelte-ignore a11y_no_static_element_interactions -->
<div class="desktop"
  data-drop={desk.path || undefined} ondragover={fileOver} ondrop={fileDrop}
  onpointerdown={(e) => {
    if (e.target !== e.currentTarget) return
    if (!e.ctrlKey && !e.metaKey) selected = []
    wm.active = 0
    band(e, (names) => (selected = names), selected)
  }}
  oncontextmenu={(e) => (e.target === e.currentTarget ? desktopMenu(e) : (e.target as Element).closest(TEXT) || e.preventDefault())}>
  {#each items as item (item.id)}
    {const cell = $derived(cells[item.id]!)}
    {const c = $derived(item.container)}
    {const moving = $derived(drag?.ids.includes(item.id) ? drag : null)}
    {const at = $derived(item.file?.dir ? join(desk.path, item.file.name) : undefined)}
    <button class={['icon', { sel: selected.includes(item.id), off: c && c.state !== 'running', cut: item.file && clipboard.cut && clipboard.paths.includes(join(desk.path, item.file.name)) }]}
      style:left="{cell[0] * CW + (moving?.dx ?? 0)}px" style:top="{cell[1] * CH + (moving?.dy ?? 0)}px"
      style:z-index={moving ? 1 : 0} style:pointer-events={moving ? 'none' : undefined}
      title={c ? `${c.title}\n${c.status}${c.update ? t`\nUpdate available` : ''}` : item.label} data-name={item.id} data-drop={at}
      onpointerdown={(e) => press(e, item)} ondblclick={item.run} onkeydown={(e) => keys(e, item)} onfocus={() => selected.length || (selected = [item.id])}
      oncontextmenu={(e) => itemMenu(e, item)}>
      <span class="pic">
        {#if c}
          <AppIcon src={c.icon} />
          {#if c.web}<span class="arrow"><Icon name="link" size={32} /></span>{/if}
          {#if c.state === 'running' && c.health === 'unhealthy'}<span class="badge"><Icon name="warning" size={16} /></span>
          {:else if c.state !== 'running'}<span class="badge stop"></span>
          {/if}
        {:else}<Icon name={item.icon!} size={32} />{#if item.file?.link}<span class="arrow"><Icon name="link" size={32} /></span>{/if}{/if}
      </span>
      <span class="label">{item.label}</span>
    </button>
  {/each}
  {#if server.appsError}
    <div class="notice"><Icon name="warning" /> {tr(server.appsError)}</div>
  {:else if desk.error}
    <div class="notice"><Icon name="warning" /> {t`The files of the desktop can't be shown: ${desk.error}`}</div>
  {/if}

  <div class="windows">
    {#each wm.windows as win (win.id)}
      {#if win.app === 'terminal'}
        {#await terminal() then m}<Window {win} content={m.default} />{/await}
      {:else}
        <Window {win} content={apps[win.app]} />
      {/if}
    {/each}
    {#if wm.snap}<div class="snap" style:left="{wm.snap.x}px" style:top="{wm.snap.y}px" style:width="{wm.snap.w}px" style:height="{wm.snap.h}px" style:z-index={1e6 - 1 + (wm.windows.find((w) => w.id === wm.active)?.z ?? 0)}></div>{/if}
    {#if wm.ghost}<div class="ghost" style:left="{wm.ghost.x}px" style:top="{wm.ghost.y}px" style:width="{wm.ghost.w}px" style:height="{wm.ghost.h}px"></div>{/if}
  </div>
</div>
<Taskbar />
<ContextMenu />
{#if files.items.length && !drag}<DragGhost />{/if}
{#if !session.online || server.stats?.power.action === 'service'}
  <div class="offline"><Icon name="warning" /> {server.stats?.power.action === 'service' ? t`Stevedore95 is restarting. Your apps keep running...` : t`Connection to the server lost. Trying again...`}</div>
{:else if planned}
  <div class="offline"><Icon name="warning" /> {planned}</div>
{/if}

<style>
  .desktop { position: absolute; inset: 0 0 var(--taskbar); }
  .wall { position: absolute; inset: 0 0 var(--taskbar); overflow: hidden; } .wall.under { bottom: 0; }
  .windows { position: absolute; inset: 0; pointer-events: none; z-index: 2; }
  .windows > :global(.window) { pointer-events: auto; }
  .ghost { position: absolute; z-index: 4000000; pointer-events: none; padding: 4px; background: repeating-conic-gradient(#000 0 25%, #fff 0 50%) 0 0 / 2px 2px; mask: linear-gradient(#000 0 0) content-box exclude, linear-gradient(#000 0 0); }
  .snap { position: absolute; pointer-events: none; background: #ffffff40; box-shadow: inset 0 0 0 1px var(--dark); }
  .icon, .icon:not(:disabled):active { position: absolute; width: 82px; min-width: 0; height: 84px; padding: 8px 4px 0; flex-direction: column; justify-content: flex-start; gap: 5px; background: none; box-shadow: none; color: var(--desk-text); touch-action: none; }
  .icon:focus-visible { outline: 0; }
  .pic { position: relative; width: 32px; height: 32px; }
  .label { max-width: 100%; padding: 1px 3px; white-space: normal; overflow-wrap: anywhere; display: -webkit-box; -webkit-line-clamp: 2; line-clamp: 2; -webkit-box-orient: vertical; overflow: hidden; }
  .sel .label { background: var(--select); outline: 1px dotted #ff0; outline-offset: -1px; }
  .sel .pic :global(img), .sel .pic > :global(svg) { filter: brightness(.7) sepia(1) hue-rotate(190deg) saturate(3); }
  .icon.cut { opacity: .5; }
  .off .pic :global(img), .off .pic > :global(svg) { filter: grayscale(1); opacity: .65; }
  .arrow { position: absolute; left: 0; bottom: 0; line-height: 0; }
  .badge { position: absolute; right: -5px; bottom: -3px; line-height: 0; }
  .stop { width: 9px; height: 9px; background: #c00000; border: 1px solid #fff; }
  .notice { position: absolute; right: 10px; bottom: 10px; max-width: 340px; padding: 6px 8px; background: var(--tip); color: var(--tip-text); border: 1px solid var(--tip-line); }
  .offline { position: fixed; top: 10px; left: 50%; translate: -50%; z-index: 95000; padding: 6px 10px; background: var(--tip); color: var(--tip-text); border: 1px solid var(--tip-line); }
</style>
