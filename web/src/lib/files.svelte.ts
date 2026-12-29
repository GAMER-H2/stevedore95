// What can be done with files, shared by File Explorer and the desktop.
import { locale, t, tr } from './i18n'
import { agentItem } from './agents'
import { download, get, post, q } from './api'
import { clipboard } from './clipboard.svelte'
import { alert, confirm, prompt, showError } from './dialogs.svelte'
import { basename, bytes, date, join, parent } from './format'
import { finish, follow, newTask, quiet } from './jobs.svelte'
import { mountItem } from './mount.svelte'
import { canBeWallpaper, kindOf, sendFile } from './media'
import { isAdmin, session } from './session.svelte'
import { saveSettings, server } from './state.svelte'
import type { FileEntry, JobView, Shelved } from './types'
import { foldersOf, picked, type Upload } from './upload'
import { open } from './windows/wm.svelte'
import type { IconName } from '../ui/icons'
import type { MenuItem } from '../ui/menu.svelte'

/** The folder with the files on the desktop. Its path is empty for users who can't see it. */
export const desk = $state({ path: '', write: false, entries: [] as FileEntry[], error: '' })
export async function loadDesk() {
  try {
    const r = await get<{ path: string; write: boolean; entries: FileEntry[] }>('/desktop')
    const entries = sorted(r.entries.filter((e) => !e.name.startsWith('.')))
    if (JSON.stringify(entries) !== JSON.stringify(desk.entries)) desk.entries = entries
    Object.assign(desk, { path: r.path, write: r.write, error: '' })
  } catch (e) {
    desk.error = tr((e as Error).message)
  }
}

const sorted = (list: FileEntry[]) =>
  list.sort((a, b) => (a.dir !== b.dir ? (a.dir ? -1 : 1) : a.name.localeCompare(b.name, undefined, { numeric: true, sensitivity: 'base' })))

/** Counts changes, so that every window showing one of the folders loads it again. */
export const changes = $state({ n: 0, dirs: [] as string[] })
export function changed(...dirs: string[]) {
  changes.dirs = dirs
  changes.n++
}

export const inside = (p: string, dir: string) => p === dir || dir === '/' || p.startsWith(dir + '/')
/** Limited users can only change folders they were given for writing. */
export const writable = (p: string) => isAdmin() || (session.user?.folders ?? []).some((f) => f.write && inside(p, f.path))

const icons = { image: 'picture', video: 'film', audio: 'sound', pdf: 'pdf', '': '' } as const
export const iconOf = (e: FileEntry): IconName => (e.dir ? 'folder' : icons[kindOf(e.name)] || (/\.(txt|md|log|ya?ml|toml|json|conf|ini|env|sh|py|js|ts|go|rs|c|h|cpp|cs|java|php|rb|lua|css|html?|xml|sql)$/i.test(e.name) ? 'notepad' : 'file'))

const BINARY = /\.(wma|aiff?|ape|midi?|ac3|dts|zip|gz|xz|zst|7z|rar|tar|iso|img|exe|deb|bin|db|sqlite)$/i
/** Opens a file in Preview or Notepad. Preview can go through the others next to it. */
export async function openFile(dir: string, e: FileEntry, others: FileEntry[]) {
  const p = join(dir, e.name)
  if (kindOf(e.name)) return void open('preview', { path: p, files: others.filter((x) => !x.dir && kindOf(x.name)).map((x) => join(dir, x.name)) }, { title: e.name })
  await openText(p, e.name)
}
async function openText(p: string, name: string) {
  let why = t`This kind of file can't be opened here.`
  if (!BINARY.test(name)) {
    try {
      return void open('notepad', { file: await get('/files/text?path=' + q(p)) })
    } catch (err) {
      why = (err as Error).message
    }
  }
  if (await confirm(t`${name}\n\n${why}\n\nDownload it to this computer instead?`, t`Open`, t`Download`)) download(p).catch(showError)
}
export const folderWindow = (p: string) => open('explorer', { path: p }, { title: p, icon: 'folder' })

/** Opens a file or folder that somebody linked to, with the rights of the user. */
export async function openPath(path: string) {
  path = path.replace(/(.)\/+$/, '$1')
  const folder = await get('/files?path=' + q(path)).then(() => true, () => false)
  if (folder) return void folderWindow(path)
  try {
    const list = (await get<{ entries: FileEntry[] }>('/files?path=' + q(parent(path)))).entries, e = list.find((x) => x.name === basename(path))
    if (!e) throw new Error(t`${path} doesn't exist any more.`)
    await openFile(parent(path), e, list)
  } catch (e) {
    showError(e, t`Open`)
  }
}

/** Runs something that changes folders, and shows what they hold afterwards. */
async function change(fn: () => Promise<unknown>, ...dirs: string[]) {
  try {
    await fn()
  } catch (e) {
    showError(e, t`File Explorer`)
  }
  changed(...dirs)
}
const job = async (op: string, body: object) => follow(await post<JobView>('/files/' + op, body))

export async function newFolder(dir: string) {
  const name = await prompt(t`Name of the new folder:`, t`New Folder`, t`New Folder`)
  if (name) await change(() => post('/files/mkdir', { path: dir, name }), dir)
}
/** Resolves to the new name if it was changed. */
export async function rename(dir: string, e: FileEntry): Promise<string | undefined> {
  const name = await prompt(t`Rename ${e.name} to:`, t`Rename`, e.name)
  if (!name || name === e.name) return
  let done = false
  await change(async () => (await post('/files/rename', { path: join(dir, e.name), name }), (done = true)), dir)
  return done ? name : undefined
}
export async function remove(dir: string, list: FileEntry[]) {
  if (!list.length) return
  const what = list.length === 1 ? list[0]!.name : t`these ${list.length} items`
  const ok = await confirm(t`Permanently delete ${what}?\n\nThere is no Recycle Bin on the server, so this can't be undone.`, t`Confirm Delete`, t`Delete`, 'warning')
  if (ok) await change(() => job('delete', { paths: list.map((e) => join(dir, e.name)) }), dir)
}
export function copy(paths: string[], cut: boolean) {
  if (paths.length) Object.assign(clipboard, { paths, cut })
}
export async function paste(dest: string) {
  if (!clipboard.paths.length) return
  const paths = [...clipboard.paths], cut = clipboard.cut
  if (cut) clipboard.paths = []
  await change(() => job(cut ? 'move' : 'copy', { paths, dest }), dest, ...paths.map(parent))
}
/** For dragging: a progress window only appears if it takes a while. */
export const transfer = (paths: string[], dest: string, op: 'move' | 'copy') =>
  change(async () => quiet(await post<JobView>('/files/' + op, { paths, dest })), dest, ...paths.map(parent))

export async function upload(dest: string, found: Upload[] | Promise<Upload[]>) {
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
  changed(dest)
}
let input: HTMLInputElement
/** Asks for files, or for a folder, of this computer. */
export function pickUpload(dest: string, folder: boolean) {
  input = document.createElement('input')
  Object.assign(input, { type: 'file', multiple: !folder, webkitdirectory: folder, onchange: () => upload(dest, picked(input)).catch((e) => showError(e, t`Upload`)) })
  input.click()
}

async function setWallpaper(path: string) {
  try {
    const w = await post<Shelved>('/wallpapers/copy', { path })
    await saveSettings({ ...server.settings!, wallpaper: w.name })
  } catch (e) {
    showError(e, t`Wallpaper`)
  }
}
async function info(dir: string, e: FileEntry) {
  await alert(t`${join(dir, e.name)}\n\nType: ${e.link ? t`link to ${e.link}` : e.dir ? t`folder` : t`file`}\nSize: ${e.dir ? '-' : t`${bytes(e.size)} (${e.size.toLocaleString(locale)} bytes)`}\nChanged: ${date(e.modTime)}\nOwner: ${e.owner}\nPermissions: ${e.mode}`, t`Properties`)
}

/** The menu of the chosen files. The first one was clicked. */
export function fileMenu(dir: string, list: FileEntry[], can: boolean, does: { open: () => unknown; rename: () => unknown; tab?: (path: string) => void }): MenuItem[] {
  const e = list[0]!, one = list.length === 1, p = join(dir, e.name)
  const paths = list.map((x) => join(dir, x.name))
  return [
    { label: t`Open`, bold: true, disabled: !one, run: does.open },
    ...(one && e.dir && does.tab ? [{ label: t`Open in New Tab`, run: () => does.tab!(p) }, { label: t`Open in New Window`, run: () => folderWindow(p) }] : []),
    { label: e.dir ? t`Download as Zip` : t`Download`, disabled: !one, run: () => download(p).catch(showError) },
    ...(one && /\.svg$/i.test(e.name) ? [{ label: t`Edit as Text`, run: () => openText(p, e.name) }] : []),
    ...(one && !e.dir && canBeWallpaper(e.name) ? [{ label: t`Set as Wallpaper`, run: () => setWallpaper(p) }] : []),
    null,
    { label: t`Cut`, disabled: !can, run: () => copy(paths, true) },
    { label: t`Copy`, run: () => copy(paths, false) },
    { label: t`Paste into Folder`, disabled: !can || !e.dir || !one || !clipboard.paths.length, run: () => paste(p) },
    null,
    { label: t`Delete`, disabled: !can, run: () => remove(dir, list) },
    { label: t`Rename`, disabled: !one || !can, run: does.rename },
    ...(one && e.dir && (isAdmin() || mountItem(p).length) ? [null, ...mountItem(p)] : []),
    ...(isAdmin() && one && e.dir ? [{ label: t`Share...`, run: () => open('share', { path: p }) }, { label: t`Back Up...`, run: () => open('backup', { source: p, name: e.name, done: () => {} }) }] : []),
    ...(can && one && e.dir ? agentItem(p) : []),
    { label: t`Properties`, disabled: !one, run: () => info(dir, e) },
  ]
}
