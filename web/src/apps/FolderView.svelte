<script lang="ts" module>
  import { t } from '../lib/i18n'
  export const HOME = t`My Computer`
</script>

<script lang="ts">
  // One folder, with its toolbar. Explorer shows one for each tab.
  import { locale } from '../lib/i18n'
  import { tick, untrack } from 'svelte'
  import { download, get, post, q } from '../lib/api'
  import { clipboard } from '../lib/clipboard.svelte'
  import { alert, choose, confirm, prompt, showError } from '../lib/dialogs.svelte'
  import { basename, bytes, date, join, parent } from '../lib/format'
  import { finish, follow, newTask } from '../lib/jobs.svelte'
  import { canBeWallpaper, kindOf, sendFile } from '../lib/media'
  import { isAdmin, session } from '../lib/session.svelte'
  import { saveSettings, server } from '../lib/state.svelte'
  import type { FileEntry, JobView, Listing, Overview, Shelved } from '../lib/types'
  import { volumes } from '../lib/storage'
  import { open, wm, type Win } from '../lib/wm.svelte'
  import { dropped, foldersOf, picked, type Upload } from '../lib/upload'
  import Icon from '../ui/Icon.svelte'
  import type { IconName } from '../ui/icons'
  import { scrollBack } from '../lib/scroll'
  import { showMenu } from '../ui/menu.svelte'
  import Computer from './Computer.svelte'

  const BINARY = /\.(wma|aiff?|ape|midi?|ac3|dts|zip|gz|xz|zst|7z|rar|tar|iso|img|exe|deb|bin|db|sqlite)$/i

  /** A folder and how far it was scrolled. */
  type Place = [path: string, top: number]
  let { win, path = $bindable(), shown, tab }: { win: Win; path: string; shown: boolean; /** Opens a folder in a new tab. */ tab: (path: string) => void } = $props()
  const uid = $props.id()
  // svelte-ignore state_referenced_locally
  let address = $state(path)
  let pane = $state<HTMLElement>()
  let list = $state<Listing | null>(null)
  let error = $state('')
  let back = $state<Place[]>([])
  let forward = $state<Place[]>([])
  let selected = $state<string[]>([])
  let anchor = ''
  let hidden = $state(false)
  let view = $state<'icons' | 'details'>((localStorage.getItem('s95-view') as 'icons') ?? 'icons')
  let sort = $state<{ by: 'name' | 'size' | 'modTime'; desc: boolean }>({ by: 'name', desc: false })
  let dropping = $state(false)
  let picker = $state<HTMLInputElement>()
  let folderPicker = $state<HTMLInputElement>()
  let request = 0

  const entries = $derived(
    (list?.entries ?? [])
      .filter((e) => hidden || !e.name.startsWith('.'))
      .sort((a, b) => {
        if (a.dir !== b.dir) return a.dir ? -1 : 1
        const c = sort.by === 'size' ? a.size - b.size : sort.by === 'modTime' ? a.modTime.localeCompare(b.modTime) : 0
        return (c || a.name.localeCompare(b.name, undefined, { numeric: true, sensitivity: 'base' })) * (sort.desc ? -1 : 1)
      }),
  )
  const chosen = $derived(entries.filter((e) => selected.includes(e.name)))
  const paths = $derived(chosen.map((e) => join(path, e.name)))
  const atHome = $derived(path === HOME)
  const shared = $derived(isAdmin() ? [] : (session.user?.folders ?? []))
  const inside = (p: string, dir: string) => p === dir || p.startsWith(dir + '/')
  /** Limited users can only change folders they were given for writing. */
  const canWrite = $derived(isAdmin() || shared.some((f) => f.write && inside(path, f.path)))
  // Every mounted data disk and pool, so they are one click away from anywhere.
  let drives = $state<[string, IconName, string][]>([])
  const places = $derived<[string, IconName, string][]>(!isAdmin() ? [[HOME, 'computer', HOME], ...shared.map((f): [string, IconName, string] => [basename(f.path), 'folder', f.path])] : [
    [HOME, 'computer', HOME], [t`Root folder`, 'disk', '/'], [t`Home folders`, 'folder', '/home'],
    [t`Apps`, 'crate', server.settings?.stacksDir ?? '/opt/stacks'],
    ...drives,
  ])
  async function loadDrives() {
    const o = await get<Overview>('/disks')
    const disks = [...new Set(volumes(o).flatMap((d) => d.mounts))].filter((m) => m !== '/' && !m.startsWith('/boot')).sort()
    drives = [...o.pools.filter((p) => p.mounted).map((p): [string, IconName, string] => [basename(p.mountpoint), 'pool', p.mountpoint]),
      ...disks.map((m): [string, IconName, string] => [basename(m), 'disk', m])]
  }
  if (isAdmin()) loadDrives().catch(() => {})

  $effect(() => localStorage.setItem('s95-view', view))
  $effect(() => {
    if (!shown) return
    win.nav = (b) => history(b ? 'back' : 'forward')
    win.title = atHome ? HOME : path
    win.icon = atHome ? 'computer' : 'folder'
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
    address = path
    if (atHome) return void ((list = null), (error = ''), scroll())
    const mine = ++request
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

  const here = (): Place => [path, pane?.scrollTop ?? 0]
  function go(to: string, record = true) {
    if (record) wanted = 0
    to = to.trim()
    if (to !== HOME) to = to.length > 1 ? to.replace(/\/+$/, '') || '/' : to || '/'
    if (record && to !== path) {
      back = [...back, here()]
      forward = []
    }
    if (to !== path) list = null
    path = to
    selected = []
    load()
  }
  const goUp = () => go(path === '/' || shared.some((f) => f.path === path) ? HOME : parent(path))
  function history(from: 'back' | 'forward') {
    const stack = from === 'back' ? back : forward
    const to = stack.at(-1)
    if (to === undefined) return
    if (from === 'back') ((back = back.slice(0, -1)), (forward = [...forward, here()]))
    else ((forward = forward.slice(0, -1)), (back = [...back, here()]))
    wanted = to[1]
    go(to[0], false)
  }

  const inWindow = (p: string) => open('explorer', { path: p }, { title: p, icon: 'folder' })
  /** The menu of a folder that isn't one of the files, such as those on the left. */
  const folderMenu = (ev: MouseEvent, p: string) => showMenu(ev, [
    { label: t`Open`, bold: true, run: () => go(p) },
    { label: t`Open in new tab`, run: () => tab(p) },
    { label: t`Open in new window`, run: () => inWindow(p) },
  ])
  /** The middle button opens a tab, as in browsers. */
  const middle = (p: string) => ({
    onmousedown: (e: MouseEvent) => e.button === 1 && e.preventDefault(), // no scrolling with the mouse
    onauxclick: (e: MouseEvent) => e.button === 1 && tab(p),
  })

  function click(e: MouseEvent, name: string) {
    if (e.shiftKey && anchor) {
      const names = entries.map((x) => x.name)
      const [a, b] = [names.indexOf(anchor), names.indexOf(name)].sort((x, y) => x - y)
      selected = names.slice(a, b! + 1)
      return
    }
    anchor = name
    if (e.ctrlKey || e.metaKey) selected = selected.includes(name) ? selected.filter((n) => n !== name) : [...selected, name]
    else selected = [name]
  }

  async function openEntry(e: FileEntry) {
    const p = join(path, e.name)
    if (e.dir) return go(p)
    if (kindOf(e.name)) return open('viewer', { path: p, files: entries.filter((x) => !x.dir && kindOf(x.name)).map((x) => join(path, x.name)) }, { title: e.name })
    await openText(p, e.name)
  }
  async function openText(p: string, name: string) {
    let why = t`This kind of file can't be opened here.`
    if (!BINARY.test(name)) {
      try {
        return open('notepad', { file: await get('/files/text?path=' + q(p)) })
      } catch (err) {
        why = (err as Error).message
      }
    }
    if (await confirm(t`${name}\n\n${why}\n\nDownload it to this computer instead?`, t`Open`, t`Download`)) download(p).catch(showError)
  }

  async function run(fn: () => Promise<unknown>) {
    try {
      await fn()
    } catch (e) {
      showError(e, t`File Explorer`)
    }
    await load()
  }
  const job = (op: string, body: object) => run(async () => follow(await post<JobView>('/files/' + op, body)))

  async function newFolder() {
    const name = await prompt(t`Name of the new folder:`, t`New Folder`, t`New Folder`)
    if (name) await run(() => post('/files/mkdir', { path, name }))
  }
  async function rename() {
    const e = chosen[0]
    if (!e || chosen.length !== 1) return
    const name = await prompt(t`Rename ${e.name} to:`, t`Rename`, e.name)
    if (name && name !== e.name) await run(() => post('/files/rename', { path: join(path, e.name), name }))
  }
  async function remove() {
    if (!paths.length) return
    const what = chosen.length === 1 ? chosen[0]!.name : t`these ${chosen.length} items`
    const ok = await confirm(t`Permanently delete ${what}?\n\nThere is no Recycle Bin on the server, so this can't be undone.`, t`Confirm Delete`, t`Delete`, 'warning')
    if (ok) await job('delete', { paths })
  }
  function copy(cut: boolean) {
    if (paths.length) Object.assign(clipboard, { paths, cut })
  }
  async function paste(dest = path) {
    if (!clipboard.paths.length) return
    const body = { paths: [...clipboard.paths], dest }
    const cut = clipboard.cut
    if (cut) clipboard.paths = []
    await job(cut ? 'move' : 'copy', body)
  }

  async function upload(found: Upload[] | Promise<Upload[]>) {
    if (atHome) return
    const dest = path
    const files = await found
    if (!files.length) return
    const real = files.filter((f) => f.file)
    const folders = foldersOf(files)
    const task = newTask(real.length || !folders.length ? (real.length === 1 ? t`Uploading 1 file` : t`Uploading ${real.length} files`) : folders.length === 1 ? t`Uploading 1 folder` : t`Uploading ${folders.length} folders`)
    const total = real.reduce((n, f) => n + f.file!.size, 0) || 1
    let sent = 0
    let failed = 0
    const step = async (what: Promise<unknown>) => {
      const err = await what.then(() => '', (e: Error) => e.message)
      if (!err) return
      failed++
      task.log += t`  Failed: ${err}\n`
    }
    for (const f of folders) {
      task.log += f + '/\n'
      await step(post('/files/mkdir', { path: parent(join(dest, f)), name: basename(f), keep: true }))
    }
    for (const { path: name, file } of real) {
      task.log += name + '\n'
      await step(sendFile(`/files/upload?dir=${q(parent(join(dest, name)))}&name=${q(basename(name))}`, file!, (n) => (task.progress = ((sent + n) / total) * 100)))
      sent += file!.size
    }
    finish(task, failed ? t`${failed} of ${real.length + folders.length} could not be uploaded.` : undefined)
    await load()
  }
  function drop(e: DragEvent) {
    e.preventDefault()
    dropping = false
    if (!atHome && e.dataTransfer) upload(dropped(e.dataTransfer)).catch((e) => showError(e, t`Upload`))
  }

  async function setWallpaper(name: string) {
    try {
      const w = await post<Shelved>('/wallpapers/copy', { path: join(path, name) })
      await saveSettings({ ...server.settings!, wallpaper: w.name })
    } catch (e) {
      showError(e, t`Wallpaper`)
    }
  }
  async function info(e: FileEntry) {
    await alert(t`${join(path, e.name)}\n\nType: ${e.link ? t`link to ${e.link}` : e.dir ? t`folder` : t`file`}\nSize: ${e.dir ? '-' : t`${bytes(e.size)} (${e.size.toLocaleString(locale)} bytes)`}\nChanged: ${date(e.modTime)}\nOwner: ${e.owner}\nPermissions: ${e.mode}`, t`Properties`)
  }

  function entryMenu(ev: MouseEvent, e: FileEntry) {
    if (!selected.includes(e.name)) selected = [e.name]
    const one = selected.length === 1
    showMenu(ev, [
      { label: t`Open`, bold: true, disabled: !one, run: () => openEntry(e) },
      ...(one && e.dir ? [{ label: t`Open in new tab`, run: () => tab(join(path, e.name)) }, { label: t`Open in new window`, run: () => inWindow(join(path, e.name)) }] : []),
      { label: e.dir ? t`Download as zip` : t`Download`, disabled: !one, run: () => download(join(path, e.name)).catch(showError) },
      ...(one && /\.svg$/i.test(e.name) ? [{ label: t`Edit as text`, run: () => openText(join(path, e.name), e.name) }] : []),
      ...(one && !e.dir && canBeWallpaper(e.name) ? [{ label: t`Set as wallpaper`, run: () => setWallpaper(e.name) }] : []),
      null,
      { label: t`Cut`, disabled: !canWrite, run: () => copy(true) },
      { label: t`Copy`, run: () => copy(false) },
      { label: t`Paste into folder`, disabled: !canWrite || !e.dir || !one || !clipboard.paths.length, run: () => paste(join(path, e.name)) },
      null,
      { label: t`Delete`, disabled: !canWrite, run: remove },
      { label: t`Rename`, disabled: !one || !canWrite, run: rename },
      ...(isAdmin() && one && e.dir ? [null, { label: t`Share...`, run: () => open('share', { path: join(path, e.name) }) }, { label: t`Back up...`, run: () => open('backup', { source: join(path, e.name), name: e.name, done: () => {} }) }] : []),
      { label: t`Properties`, disabled: !one, run: () => info(e) },
    ])
  }
  const paneMenu = (ev: MouseEvent) => showMenu(ev, [
    { label: t`Refresh`, run: load },
    { label: hidden ? t`Don't show hidden files` : t`Show hidden files`, run: () => (hidden = !hidden) },
    null,
    { label: t`Paste`, disabled: !canWrite || !clipboard.paths.length, run: () => paste() },
    { label: t`Upload files...`, disabled: !canWrite, run: () => picker?.click() },
    { label: t`Upload folder...`, disabled: !canWrite, run: () => folderPicker?.click() },
    null,
    { label: t`New folder...`, disabled: !canWrite, run: newFolder },
    { label: t`New text file...`, disabled: !canWrite, run: () => open('notepad', { dir: path }) },
  ])

  function key(e: KeyboardEvent) {
    if ((e.target as HTMLElement).tagName === 'INPUT') return
    const mod = e.ctrlKey || e.metaKey
    const k = e.key.toLowerCase()
    const act =
      mod && k === 'a' ? () => (selected = entries.map((x) => x.name)) : mod && k === 'c' ? () => copy(false) : mod && k === 'x' ? () => copy(true)
      : mod && k === 'v' ? () => paste() : k === 'delete' ? remove : k === 'f2' ? rename
      : k === 'backspace' ? goUp : k === 'enter' && chosen.length === 1 ? () => openEntry(chosen[0]!) : null
    if (!act || atHome) return
    e.preventDefault()
    act()
  }
  function sortBy(by: typeof sort.by) {
    sort = { by, desc: sort.by === by && !sort.desc }
  }
  const icons = { image: 'picture', video: 'film', audio: 'sound', pdf: 'pdf', '': '' } as const
  const icon = (e: FileEntry): IconName => (e.dir ? 'folder' : icons[kindOf(e.name)] || (/\.(txt|md|log|ya?ml|toml|json|conf|ini|env|sh|py|js|ts|go|rs|c|h|cpp|cs|java|php|rb|lua|css|html?|xml|sql)$/i.test(e.name) ? 'notepad' : 'file'))
  const press = (e: PointerEvent, f: FileEntry) => e.pointerType === 'touch' && e.isPrimary && openEntry(f)
</script>

<!-- svelte-ignore a11y_no_static_element_interactions -->
<div class="explorer" onkeydown={key}>
  <div class="toolbar">
    <button class="tool" disabled={!back.length} onclick={() => history('back')}>{t`Back`}</button>
    <button class="tool" disabled={!forward.length} onclick={() => history('forward')}>{t`Forward`}</button>
    <button class="tool" disabled={atHome} onclick={goUp}><Icon name="up" />{t`Up`}</button>
    <button class="tool" onclick={() => tab(path)}>{t`New tab`}</button>
    <div class="sep"></div>
    {#if !atHome}
      <button class="tool" disabled={!chosen.length || !canWrite} onclick={() => copy(true)}>{t`Cut`}</button>
      <button class="tool" disabled={!chosen.length} onclick={() => copy(false)}>{t`Copy`}</button>
      <button class="tool" disabled={!clipboard.paths.length || !list || !canWrite} onclick={() => paste()}>{t`Paste`}</button>
      <button class="tool" disabled={!chosen.length || !canWrite} onclick={remove}>{t`Delete`}</button>
      <div class="sep"></div>
      <button class="tool" disabled={!list || !canWrite} onclick={newFolder}>{t`New folder`}</button>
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
  <div class="panes">
    <div class="tree sunken">
      {#each places as [label, ic, to] (to)}
        <button class={['place', { sel: path === to }]} title={to} onclick={() => go(to)} oncontextmenu={(e) => folderMenu(e, to)} {...middle(to)}><Icon name={ic} /><span class="label">{label}</span></button>
      {/each}
    </div>
    <!-- svelte-ignore a11y_no_noninteractive_tabindex, a11y_click_events_have_key_events, a11y_no_noninteractive_element_interactions -->
    <div class={['files sunken', { dropping }]} bind:this={pane} tabindex="0" role="group" aria-label={t`Files`}
      onclick={(e) => e.target === e.currentTarget && (selected = [])} oncontextmenu={(e) => !atHome && list && paneMenu(e)}
      ondragover={(e) => !atHome && (e.preventDefault(), (dropping = true))} ondragleave={() => (dropping = false)} ondrop={drop}>
      {#if atHome && isAdmin()}<Computer {go} menu={folderMenu} />
      {:else if atHome}
        {#if !shared.length}<p class="note muted">{t`No folders have been shared with you. An admin can add some in Settings, under Accounts.`}</p>{/if}
        <div class="grid">{#each shared as f (f.path)}
          <button class="entry" title="{f.path}{f.write ? '' : t` (read only)`}" ondblclick={() => go(f.path)} oncontextmenu={(e) => folderMenu(e, f.path)} {...middle(f.path)} onpointerup={(e) => e.pointerType === 'touch' && go(f.path)}><Icon name="folder" size={32} /><span class="name">{basename(f.path)}</span></button>
        {/each}</div>
      {:else if error}<p class="note"><Icon name="error" /> {error}</p>
      {:else if !list}<p class="note">{t`Loading...`}</p>
      {:else if !entries.length}<p class="note muted">{t`This folder is empty.`}</p>
      {:else if view === 'icons'}
        <div class="grid">
          {#each entries as e (e.name)}
            <button class={['entry', { sel: selected.includes(e.name), cut: clipboard.cut && clipboard.paths.includes(join(path, e.name)) }]} title={e.name}
              onclick={(ev) => click(ev, e.name)} ondblclick={() => openEntry(e)} onpointerup={(ev) => press(ev, e)} oncontextmenu={(ev) => entryMenu(ev, e)} {...(e.dir ? middle(join(path, e.name)) : {})}>
              <span class="pic"><Icon name={icon(e)} size={32} />{#if e.link}<span class="arrow"><Icon name="link" size={32} /></span>{/if}</span><span class="name">{e.name}</span>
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
              <tr class={{ sel: selected.includes(e.name), cut: clipboard.cut && clipboard.paths.includes(join(path, e.name)) }}
                onclick={(ev) => click(ev, e.name)} ondblclick={() => openEntry(e)} onpointerup={(ev) => press(ev, e)} oncontextmenu={(ev) => entryMenu(ev, e)} {...(e.dir ? middle(join(path, e.name)) : {})}>
                <td><Icon name={icon(e)} /> {e.name}</td><td class="num">{e.dir ? '' : bytes(e.size)}</td><td>{date(e.modTime)}</td><td>{e.owner}</td><td>{e.mode}</td>
              </tr>
            {/each}
          </tbody>
        </table>
      {/if}
    </div>
  </div>
  <div class="status">
    {#if atHome}<span class="grow">{isAdmin() ? t`Disks and merged drives` : shared.length === 1 ? t`1 folder shared with you` : t`${shared.length} folders shared with you`}</span>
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
  .place.sel { background: var(--select); color: #fff; }
  .files { flex: 1; min-width: 0; padding: 2px; overflow: auto; outline: 0; }
  .files.dropping { background: #d0e0ff; }
  .note { padding: 12px; }
  .grid { display: grid; grid-template-columns: repeat(auto-fill, 84px); padding: 4px; }
  .entry, .entry:not(:disabled):active { min-width: 0; width: 84px; padding: 6px 3px; flex-direction: column; justify-content: flex-start; gap: 4px; background: none; box-shadow: none; }
  .entry.cut, tr.cut { opacity: .5; }
  .name { max-width: 100%; padding: 1px 3px; white-space: normal; overflow-wrap: anywhere; display: -webkit-box; -webkit-line-clamp: 3; line-clamp: 3; -webkit-box-orient: vertical; overflow: hidden; }
  .entry.sel .name { background: var(--select); color: #fff; }
  .pic { position: relative; } .arrow { position: absolute; left: 0; bottom: 0; }
  .num { text-align: right; }
  :global(.w560) .tree { display: none; }
</style>
