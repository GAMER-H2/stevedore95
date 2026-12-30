<script lang="ts" module>
  import { t } from '../../lib/i18n'
  export const HOME = t`My Computer`
</script>

<script lang="ts">
  // One folder, with its toolbar. Explorer shows one for each tab.
  import { tick, untrack } from 'svelte'
  import { get, q } from '../../lib/api'
  import { clipboard } from '../../lib/clipboard.svelte'
  import { showError } from '../../lib/dialogs.svelte'
  import { band, dragFrom, dragged } from '../../lib/windows/drag.svelte'
  import * as files from '../../lib/files.svelte'
  import { changes, desk, folderIn, folderWindow, titleOf, writable } from '../../lib/files.svelte'
  import { fileMenu, placeItems } from '../../lib/filemenu'
  import { iconOf } from '../../lib/kinds'
  import { openFile } from '../../lib/opening'
  import { BIN, bin, binIcon, binName, loadBin } from '../../lib/recycle.svelte'
  import { mountItem } from '../../lib/mount.svelte'
  import { agentItem } from '../../lib/agents'
  import { basename, byName, bytes, date, join, parent } from '../../lib/format'
  import { isAdmin, session } from '../../lib/session.svelte'
  import { server } from '../../lib/state.svelte'
  import type { FileEntry, Listing, Overview } from '../../lib/types'
  import { volumes } from '../../lib/storage'
  import { open, wm, type Win } from '../../lib/windows/wm.svelte'
  import { dropped, picked, type Upload } from '../../lib/upload'
  import Icon from '../../ui/Icon.svelte'
  import Step from '../../ui/Step.svelte'
  import type { IconName } from '../../ui/icons'
  import { d, scale } from '../../lib/look/scale.svelte'
  import { scrollBack } from '../../lib/scroll'
  import { opens, tapped } from '../../lib/touch'
  import { showMenu } from '../../ui/menu.svelte'
  import Bin from './Bin.svelte'
  import Computer from './Computer.svelte'

  /** A folder and how far it was scrolled. */
  type Place = [path: string, top: number]
  let { win, path = $bindable(), shown, tab }: { win: Win; path: string; shown: boolean; /** Opens a folder in a new tab. */ tab: (path: string) => void } = $props()
  const uid = $props.id()
  // svelte-ignore state_referenced_locally
  let address = $state(path === BIN ? binName : path)
  let pane = $state<HTMLElement>()
  let list = $state.raw<Listing | null>(null)
  let error = $state('')
  let back = $state<Place[]>([])
  let forward = $state<Place[]>([])
  let selected = $state.raw<string[]>([])
  const marked = $derived(new Set(selected)), cutting = $derived(new Set(clipboard.cut ? clipboard.paths : []))
  let anchor = ''
  /** With fingers, there is no Ctrl: while this is on, each tap chooses one more. */
  let picking = $state(false)
  let hidden = $state(false)
  let view = $state<'icons' | 'details'>((localStorage.getItem('s95-view') as 'icons') ?? 'icons')
  let sort = $state<{ by: 'name' | 'size' | 'modTime'; desc: boolean }>({ by: 'name', desc: false })
  let dropping = $state(false)
  let picker = $state<HTMLInputElement>()
  let folderPicker = $state<HTMLInputElement>()
  let request = 0
  let width = $state(0)
  /** On a narrow window, the places and the folder take turns. */
  let choosing = $state(false)
  const narrow = $derived(width > 0 && width < d(560))

  const entries = $derived(
    (list?.entries ?? [])
      .filter((e) => hidden || !e.name.startsWith('.'))
      .sort((a, b) => {
        if (a.dir !== b.dir) return a.dir ? -1 : 1
        const c = sort.by === 'size' ? a.size - b.size : sort.by === 'modTime' ? a.modTime.localeCompare(b.modTime) : 0
        return (c || byName(a.name, b.name)) * (sort.desc ? -1 : 1)
      }),
  )
  const chosen = $derived(entries.filter((e) => marked.has(e.name)))
  const paths = $derived(chosen.map((e) => join(path, e.name)))
  const atHome = $derived(path === HOME)
  const atBin = $derived(path === BIN)
  /** Not one of the other places. */
  const real = $derived(!atHome && !atBin)
  const deleted = $derived(atBin ? bin.items.filter((x) => marked.has(x.id)) : [])
  const days = $derived(server.settings?.recycleDays ?? -1)
  const shared = $derived(isAdmin() ? [] : (session.user?.folders ?? []))
  const canWrite = $derived(real && writable(path))
  // Every mounted data disk and pool, so they are one click away from anywhere.
  type Shortcut = [string, IconName, string]
  let drives = $state<Shortcut[]>([])
  const fixed = $derived<Shortcut[]>(!isAdmin() ? [[HOME, 'computer', HOME], ...shared.map((f): Shortcut => [basename(f.path), 'folder', f.path])] : [
    [HOME, 'computer', HOME], [t`Root folder`, 'disk', '/'], [t`Home folders`, 'folder', '/home'],
    ...(desk.path ? [[t`Desktop`, 'desktop', desk.path] as Shortcut] : []),
    [t`Apps`, 'crate', server.settings?.stacksDir ?? '/opt/stacks'],
  ])
  // /home and others may be on a disk of their own, and are listed once.
  const places = $derived<Shortcut[]>([...fixed, ...drives.filter((d) => !fixed.some((f) => f[2] === d[2])), [binName, binIcon(), BIN]])
  async function loadDrives() {
    const o = await get<Overview>('/disks')
    const disks = [...new Set(volumes(o).flatMap((d) => d.mounts))].filter((m) => m !== '/' && !m.startsWith('/boot')).sort()
    drives = [...o.pools.filter((p) => p.mounted).map((p): Shortcut => [basename(p.mountpoint), 'pool', p.mountpoint]),
      ...disks.map((m): Shortcut => [basename(m), 'disk', m])]
  }
  if (isAdmin()) loadDrives().catch(() => {})

  $effect(() => localStorage.setItem('s95-view', view))
  $effect(() => {
    if (!shown) return
    win.nav = (b) => history(b ? 'back' : 'forward')
    win.title = atBin ? binName : path
    win.icon = atHome ? 'computer' : atBin ? binIcon() : 'folder'
  })

  /** Where to scroll to once the folder is there. */
  let wanted: number | null = null
  async function scroll() {
    const top = wanted
    wanted = null
    await tick()
    if (top !== null && pane) scrollBack(pane, top)
  }
  async function load() {
    address = atBin ? binName : path
    const mine = ++request
    if (!real) {
      ;[list, error] = [null, '']
      if (atBin) await loadBin()
      return void (mine === request && scroll())
    }
    try {
      const l = await get<Listing>('/files?path=' + q(path))
      if (mine !== request) return
      list = l
      error = ''
      const names = new Set(l.entries.map((e) => e.name))
      selected = selected.filter((n) => names.has(n))
      scroll()
    } catch (e) {
      if (mine !== request) return
      list = null
      error = (e as Error).message
    }
  }
  load()
  // Catch changes made in other windows when coming back to this one.
  let wasActive = true
  $effect(() => {
    const active = wm.active === win.id && shown
    if (active && !wasActive && shown) untrack(() => (load(), isAdmin() && loadDrives().catch(() => {})))
    wasActive = active
  })

  $effect(() => {
    if (changes.n) untrack(() => changes.dirs.includes(path) && load())
  })

  const here = (): Place => [path, pane?.scrollTop ?? 0]
  function go(to: string, record = true) {
    if (record) wanted = 0
    choosing = picking = false
    to = to.trim()
    if (to === binName) to = BIN
    if (to !== HOME && to !== BIN) to = to.length > 1 ? to.replace(/\/+$/, '') || '/' : to || '/'
    if (record && to !== path) {
      back = [...back, here()]
      forward = []
    }
    if (to !== path) list = null
    path = to
    selected = []
    load()
  }
  const goUp = () => go(atBin || path === '/' || shared.some((f) => f.path === path) ? HOME : parent(path))
  function history(from: 'back' | 'forward') {
    const stack = from === 'back' ? back : forward
    const to = stack.at(-1)
    if (to === undefined) return
    if (from === 'back') ((back = back.slice(0, -1)), (forward = [...forward, here()]))
    else ((forward = forward.slice(0, -1)), (back = [...back, here()]))
    wanted = to[1]
    go(to[0], false)
  }

  /** The menu of a folder that isn't one of the files, such as those on the left. */
  const folderMenu = (ev: MouseEvent, p: string) => showMenu(ev, [
    { label: t`Open`, bold: true, run: () => go(p) },
    { label: t`Open in New Tab`, run: () => tab(p) },
    { label: t`Open in New Window`, run: () => folderWindow(p) },
    ...(p === HOME ? [] : p === BIN ? [null, files.emptyItem()] : [...placeItems(p), ...mountItem(p), ...agentItem(p)]),
  ])
  /** The middle button opens a tab, as in browsers. */
  const middle = (p: string) => ({
    onmousedown: (e: MouseEvent) => e.button === 1 && e.preventDefault(), // no scrolling with the mouse
    onauxclick: (e: MouseEvent) => e.button === 1 && tab(p),
  })

  function click(e: MouseEvent, name: string) {
    const names = e.shiftKey ? entries.map((x) => x.name) : []
    if (names.includes(anchor)) {
      const [a, b] = [names.indexOf(anchor), names.indexOf(name)].sort((x, y) => x - y)
      selected = names.slice(a, b! + 1)
      return
    }
    anchor = name
    if (e.ctrlKey || e.metaKey || picking) selected = selected.includes(name) ? selected.filter((n) => n !== name) : [...selected, name]
    else selected = [name]
  }

  const openEntry = (e: FileEntry) => (folderIn(path, e) ? go(folderIn(path, e)!) : openFile(path, e, entries))
  const rename = () => chosen.length === 1 && files.rename(path, chosen[0]!)
  const remove = (forever: boolean) => files.remove(path, chosen.map((e) => e.name), forever ? 'forever' : 'ask')
  const copy = (cut: boolean) => files.copy(paths, cut)
  const upload = (found: Upload[] | Promise<Upload[]>, dest = path) => void (real && files.upload(dest, found).catch((e) => showError(e, t`Upload`)))
  function drop(e: DragEvent) {
    e.preventDefault()
    dropping = false
    // Onto a folder in here, or anywhere else.
    if (e.dataTransfer) upload(dropped(e.dataTransfer), (e.target as Element).closest<HTMLElement>('[data-drop]')?.dataset.drop)
  }
  function grab(ev: PointerEvent, e: FileEntry) {
    if (ev.pointerType === 'touch') return // that scrolls
    const mine = selected.includes(e.name)
    if (!mine && !ev.ctrlKey && !ev.metaKey && !ev.shiftKey) selected = [(anchor = e.name)]
    dragFrom(ev, dragged(path, (mine ? chosen : [e]).map((x) => ({ name: x.name, title: titleOf(x), icon: iconOf(x) }))))
  }

  function entryMenu(ev: MouseEvent, e: FileEntry) {
    if (!selected.includes(e.name)) selected = picking ? [...selected, e.name] : [e.name]
    showMenu(ev, fileMenu(path, [e, ...chosen.filter((x) => x !== e)], canWrite, entries, { open: () => openEntry(e), rename, tab }))
  }
  const paneMenu = (ev: MouseEvent) => showMenu(ev, [
    { label: t`Refresh`, run: load },
    { label: hidden ? t`Don't Show Hidden Files` : t`Show Hidden Files`, run: () => (hidden = !hidden) },
    null,
    { label: t`Paste`, disabled: !canWrite || !clipboard.paths.length, run: () => files.paste(path) },
    { label: t`Paste Shortcut`, disabled: !canWrite || !clipboard.paths.length, run: () => files.makeShortcuts(clipboard.paths, path) },
    { label: t`Upload Files...`, disabled: !canWrite, run: () => picker?.click() },
    { label: t`Upload Folder...`, disabled: !canWrite, run: () => folderPicker?.click() },
    null,
    { label: t`New Folder...`, disabled: !canWrite, run: () => files.newFolder(path) },
    { label: t`New Text File...`, disabled: !canWrite, run: () => open('notepad', { dir: path }) },
    { label: t`New Shortcut...`, disabled: !canWrite, run: () => files.newShortcut(path) },
    null,
    ...placeItems(path),
    ...mountItem(path),
    ...(canWrite ? agentItem(path) : []),
  ])

  const binMenu = (ev: MouseEvent) => showMenu(ev, [{ label: t`Refresh`, run: load }, null, files.emptyItem()])

  function key(e: KeyboardEvent) {
    if ((e.target as HTMLElement).tagName === 'INPUT') return
    const mod = e.ctrlKey || e.metaKey
    const k = e.key.toLowerCase()
    const act =
      atBin ? (mod && k === 'a' ? every : k === 'delete' ? () => files.forget(deleted) : k === 'backspace' ? goUp : null)
      : mod && k === 'a' ? every : mod && k === 'c' ? () => copy(false) : mod && k === 'x' ? () => copy(true)
      : mod && k === 'v' ? () => files.paste(path) : k === 'delete' ? () => remove(e.shiftKey) : k === 'f2' ? rename
      : k === 'backspace' ? goUp : k === 'enter' && chosen.length === 1 ? () => openEntry(chosen[0]!) : null
    if (!act || atHome) return
    e.preventDefault()
    act()
  }
  function sortBy(by: typeof sort.by) {
    sort = { by, desc: sort.by === by && !sort.desc }
  }
  function press(f: FileEntry) {
    const on = opens(() => openEntry(f), (e) => click(e, f.name))
    return { ...on, onclick: (e: MouseEvent) => (picking && tapped() ? click(e, f.name) : on.onclick(e)) }
  }
  const every = () => (selected = atBin ? bin.items.map((x) => x.id) : entries.map((x) => x.name))
  // What was cut or copied goes into another folder, and taps open those again.
  $effect(() => void (clipboard.paths.length && (picking = false)))
</script>

<!-- svelte-ignore a11y_no_static_element_interactions -->
<div class="explorer" onkeydown={key}>
  <div class="toolbar">
    {#if narrow}<button class={['tool', { on: choosing }]} onclick={() => (choosing = !choosing)}>{t`Folders`}</button>{/if}
    <Step back={!!back.length} forward={!!forward.length} go={(b) => history(b ? 'back' : 'forward')} />
    <button class="tool" disabled={atHome} onclick={goUp}><Icon name="up" />{t`Up`}</button>
    <button class="tool" onclick={() => tab(path)}>{t`New tab`}</button>
    <div class="sep"></div>
    {#if atBin}
      <button class="tool" disabled={!deleted.length} onclick={() => files.restore(deleted)}>{t`Restore`}</button>
      <button class="tool" disabled={!deleted.length} onclick={() => files.forget(deleted)}>{t`Delete`}</button>
      <button class="tool" disabled={!bin.items.length} onclick={() => files.forget(bin.items, true)}>{t`Empty Recycle Bin`}</button>
    {:else if real}
      <button class="tool" disabled={!chosen.length || !canWrite} onclick={() => copy(true)}>{t`Cut`}</button>
      <button class="tool" disabled={!chosen.length} onclick={() => copy(false)}>{t`Copy`}</button>
      <button class="tool" disabled={!clipboard.paths.length || !list || !canWrite} onclick={() => files.paste(path)}>{t`Paste`}</button>
      <button class="tool" disabled={!chosen.length || !canWrite} onclick={(e) => remove(e.shiftKey)}>{t`Delete`}</button>
      <div class="sep"></div>
      <button class="tool" disabled={!list || !canWrite} onclick={() => files.newFolder(path)}>{t`New folder`}</button>
      <button class="tool" disabled={!list || !canWrite} onclick={() => picker?.click()}>{t`Upload files`}</button>
      <button class="tool" disabled={!list || !canWrite} onclick={() => folderPicker?.click()}>{t`Upload folder`}</button>
      <div class="sep"></div>
      <button class={['tool', { on: view === 'icons' }]} onclick={() => (view = 'icons')}>{t`Icons`}</button>
      <button class={['tool', { on: view === 'details' }]} onclick={() => (view = 'details')}>{t`Details`}</button>
    {/if}
  </div>
  <form class="row address" onsubmit={(e) => (e.preventDefault(), go(address))}>
    <label for="a{uid}">{t`Address`}</label><input id="a{uid}" class="grow" type="text" bind:value={address} spellcheck="false" />
  </form>
  <div class="panes" bind:clientWidth={width}>
    <div class={['tree sunken', { only: narrow, away: narrow && !choosing }]}>
      {#each places as [label, ic, to] (to)}
        <button class={['place', { sel: path === to }]} title={to === BIN ? label : to} data-drop={to === HOME ? undefined : to} onclick={() => go(to)} oncontextmenu={(e) => folderMenu(e, to)} {...middle(to)}><Icon name={ic} /><span class="label">{label}</span></button>
      {/each}
    </div>
    <!-- svelte-ignore a11y_no_noninteractive_tabindex, a11y_click_events_have_key_events, a11y_no_noninteractive_element_interactions -->
    <div class={['files sunken', { dropping, away: narrow && choosing }]} bind:this={pane} tabindex="0" role="group" aria-label={t`Files`}
      data-drop={atBin || (real && list) ? path : undefined} data-scroll onpointerdown={(e) => !atHome && band(e, (names) => (selected = names), selected)}
      onclick={(e) => !(e.target as Element).closest('[data-name], th') && !picking && (selected = [])} oncontextmenu={(e) => (atBin ? binMenu(e) : real && list && paneMenu(e))}
      ondragover={(e) => real && (e.preventDefault(), (dropping = true))} ondragleave={() => (dropping = false)} ondrop={drop}>
      {#if atBin}<Bin bind:selected chosen={deleted} />
      {:else if atHome && isAdmin()}<Computer {go} menu={folderMenu} />
      {:else if atHome}
        {#if !shared.length}<p class="hint muted">{t`No folders have been shared with you. An admin can add some in Settings, under Accounts.`}</p>{/if}
        <div class="grid">{#each shared as f (f.path)}
          <button class="entry" title="{f.path}{f.write ? '' : t` (read only)`}" data-drop={f.path} {...opens(() => go(f.path))} oncontextmenu={(e) => folderMenu(e, f.path)} {...middle(f.path)}><Icon name="folder" size={32} /><span class="name">{basename(f.path)}</span></button>
        {/each}</div>
      {:else if error}<p class="hint"><Icon name="error" /> {error}</p>
      {:else if !list}<p class="hint">{t`Loading...`}</p>
      {:else if !entries.length}<p class="hint muted">{t`This folder is empty.`}</p>
      {:else if view === 'icons'}
        <div class="grid">
          {#each entries as e (e.name)}
            <button class={['entry', { sel: marked.has(e.name), cut: cutting.has(join(path, e.name)) }]} title={titleOf(e)} data-name={e.name} data-drop={folderIn(path, e)} onpointerdown={(ev) => grab(ev, e)}
              {...press(e)} oncontextmenu={(ev) => entryMenu(ev, e)} {...(folderIn(path, e) ? middle(folderIn(path, e)!) : {})}>
              <span class="pic"><Icon name={iconOf(e)} size={32} />{#if e.link}<span class="arrow"><Icon name="link" size={32} /></span>{/if}</span><span class="name">{titleOf(e)}</span>
            </button>
          {/each}
        </div>
      {:else}
        <table class="list">
          <thead><tr>
            {#each [['name', t`Name`], ['size', t`Size`], ['modTime', t`Modified`]] as const as [by, label] (by)}
              <th aria-sort={sort.by === by ? (sort.desc ? 'descending' : 'ascending') : 'none'} onclick={() => sortBy(by)}>{label}{sort.by === by ? (sort.desc ? ' v' : ' ^') : ''}</th>
            {/each}<th>{t`Owner`}</th><th>{t`Permissions`}</th></tr></thead>
          <tbody>
            {#each entries as e (e.name)}
              <tr class={{ sel: marked.has(e.name), cut: cutting.has(join(path, e.name)) }} data-name={e.name} data-drop={folderIn(path, e)} onpointerdown={(ev) => grab(ev, e)}
                {...press(e)} oncontextmenu={(ev) => entryMenu(ev, e)} {...(folderIn(path, e) ? middle(folderIn(path, e)!) : {})}>
                <td><Icon name={iconOf(e)} /> {titleOf(e)}</td><td class="num">{e.dir ? '' : bytes(e.size)}</td><td>{date(e.modTime)}</td><td>{e.owner}</td><td>{e.mode}</td>
              </tr>
            {/each}
          </tbody>
        </table>
      {/if}
    </div>
  </div>
  {#if scale.touch && (real ? list : atBin && bin.items.length)}
    <div class="toolbar">
      {#if real}<button class={['tool', { on: picking }]} aria-pressed={picking} onclick={() => ((picking = !picking), picking || (selected = []))}>{t`Select`}</button>{/if}
      <button class="tool" disabled={!(atBin ? bin.items : entries).length} onclick={() => (every(), (picking = real))}>{t`Select all`}</button>
      <button class="tool" disabled={!selected.length} onclick={() => (selected = [])}>{t`Select none`}</button>
    </div>
  {/if}
  <div class="status">
    {#if atHome}<span class="grow">{isAdmin() ? t`Disks and merged drives` : shared.length === 1 ? t`1 folder shared with you` : t`${shared.length} folders shared with you`}</span>
    {:else if atBin}<span class="grow">{deleted.length ? t`${deleted.length} selected` : bin.items.length === 1 ? t`1 item` : t`${bin.items.length} items`}</span>
      {#if days > 0}<span>{t`Items are deleted permanently after ${days} days`}</span>{/if}
    {:else}<span class="grow">{chosen.length ? t`${chosen.length} selected` : entries.length === 1 ? t`1 item` : t`${entries.length} items`}{chosen.some((e) => !e.dir) ? `, ${bytes(chosen.reduce((n, e) => n + (e.dir ? 0 : e.size), 0))}` : ''}</span>
      <span>{list ? t`${bytes(list.free)} free of ${bytes(list.total)}` : basename(path)}</span>{/if}
  </div>
  <input type="file" multiple hidden bind:this={picker} onchange={() => (upload(picked(picker!)), (picker!.value = ''))} />
  <input type="file" webkitdirectory hidden bind:this={folderPicker} onchange={() => (upload(picked(folderPicker!)), (folderPicker!.value = ''))} />
</div>

<style>
  .explorer { flex: 1; min-height: 0; display: flex; flex-direction: column; }
  .address { padding: 2px 6px 4px; }
  .panes { flex: 1; min-height: 0; display: flex; gap: 3px; }
  .tree { width: 128px; flex: none; padding: 4px 2px; overflow: auto; }
  .place, .place:not(:disabled):active { width: 100%; min-width: 0; justify-content: flex-start; padding: 2px 4px; background: none; box-shadow: none; }
  .label { min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .place.sel { background: var(--select); color: var(--select-text); }
  .files { flex: 1; min-width: 0; padding: 2px; overflow: auto; outline: 0; }
  .files.dropping { background: #d0e0ff; }
  .hint { padding: 12px; }
  .grid { display: grid; grid-template-columns: repeat(auto-fill, 84px); padding: 4px; }
  .entry, .entry:not(:disabled):active { min-width: 0; width: 84px; padding: 6px 3px; flex-direction: column; justify-content: flex-start; gap: 4px; background: none; box-shadow: none; }
  .entry.cut, tr.cut { opacity: .5; }
  .name { max-width: 100%; padding: 1px 3px; white-space: normal; overflow-wrap: anywhere; display: -webkit-box; -webkit-line-clamp: 3; line-clamp: 3; -webkit-box-orient: vertical; overflow: hidden; }
  .entry.sel .name { background: var(--select); color: var(--select-text); }
  .pic { position: relative; } .arrow { position: absolute; left: 0; bottom: 0; }
  .num { text-align: right; }
  .tree.only { width: auto; flex: 1; } .away { display: none; }
</style>
