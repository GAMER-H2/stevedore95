// What can be done with files, shared by File Explorer and the desktop. Opening them is in opening.ts.
import { t, tr } from './i18n'
import { get, post, q } from './api'
import { clipboard } from './clipboard.svelte'
import { confirm, prompt, showError } from './dialogs.svelte'
import { basename, byName, join, parent } from './format'
import { brief, finish, follow, newTask, watch, type Task } from './jobs.svelte'
import { busy } from './live.svelte'
import { sendFile } from './media'
import { BIN, bin, binIcon, binName, loadBin } from './recycle.svelte'
import { isAdmin, session } from './session.svelte'
import { server } from './state.svelte'
import type { FileEntry, JobView, Recycled } from './types'
import { foldersOf, picked, type Upload } from './upload'
import { open } from './windows/wm.svelte'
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
  list.sort((a, b) => (a.dir !== b.dir ? (a.dir ? -1 : 1) : byName(a.name, b.name)))

/** Counts changes, so that every window showing one of the folders loads it again. */
export const changes = $state({ n: 0, dirs: [] as string[] })
export function changed(...dirs: string[]) {
  changes.dirs = dirs
  changes.n++
}

/** The name to show: shortcuts that are files keep their ending to themselves. */
export const titleOf = (e: FileEntry) => (e.via ? e.name.replace(/\.(desktop|url)$/i, '') : e.name)
/** The folder that something is, or that a shortcut leads to: the original one, not the way through the shortcut. */
export const folderIn = (dir: string, e: FileEntry) => (e.via === 'folder' || (e.dir && e.link) ? e.link : e.dir ? join(dir, e.name) : undefined)

export const inside = (p: string, dir: string) => p === dir || dir === '/' || p.startsWith(dir + '/')
/** Limited users can only change folders they were given for writing. */
export const writable = (p: string) => isAdmin() || (session.user?.folders ?? []).some((f) => f.write && inside(p, f.path))

export const folderWindow = (p: string) => open('explorer', { path: p }, p === BIN ? { title: binName, icon: binIcon() } : { title: p, icon: 'folder' })

/** Runs something that changes folders, and shows what they hold afterwards. */
async function change(fn: () => Promise<unknown>, ...dirs: string[]) {
  try {
    await fn()
  } catch (e) {
    showError(e, t`File Explorer`)
  }
  changed(...dirs)
}
/** Shows how far something is, for as long as the user wants to see it. */
function watched(title: string, work: (task: Task) => Promise<boolean>, log = false) {
  const keep = server.settings?.keepProgress, task = newTask(title, !keep), done = work(task)
  return keep ? done : brief(task, done, log)
}
async function job(path: string, body: object): Promise<boolean> {
  let v = await post<JobView | { needs: string }>(path, body)
  while ('needs' in v) {
    const { needs } = v
    if (!isAdmin()) throw new Error(t`This needs ${needs}, which isn't installed on the server. Ask an admin.`)
    if (!(await confirm(t`This needs ${needs}, which isn't installed on the server. Install it now?`, t`Archive`, t`Install`)) || !(await follow(await post<JobView>('/tools/' + needs)))) return false
    v = await post<JobView | { needs: string }>(path, body)
  }
  return watched(tr(v.title), (task) => watch(v, task))
}

export async function newFolder(dir: string) {
  const name = await prompt(t`Name of the new folder:`, t`New Folder`, t`New Folder`)
  if (name) await change(() => post('/files/mkdir', { path: dir, name }), dir)
}
/** Resolves to the new name if it was changed. */
export async function rename(dir: string, e: FileEntry): Promise<string | undefined> {
  const shown = titleOf(e), typed = await prompt(t`Rename ${shown} to:`, t`Rename`, shown)
  if (!typed || typed === shown) return
  const name = typed + e.name.slice(shown.length)
  let done = false
  await change(async () => (await post('/files/rename', { path: join(dir, e.name), name }), (done = true)), dir)
  return done ? name : undefined
}
const naming = (names: string[]) => (names.length === 1 ? names[0]! : t`these ${names.length} items`)
const sure = (names: string[]) => confirm(t`Permanently delete ${naming(names)}?\n\nThis can't be undone.`, t`Confirm Delete`, t`Delete`, 'warning')
/** Deletes for good, or puts things into the Recycle Bin. Those that it can't take are only deleted if the user wants that. */
export async function remove(dir: string, names: string[], how: 'ask' | 'recycle' | 'forever' = 'ask') {
  if (!names.length) return
  const paths = (list: string[]) => ({ paths: list.map((n) => join(dir, n)) })
  if (how === 'forever') return void ((await sure(names)) && (await change(() => job('/files/delete', paths(names)), dir)))
  if (how === 'ask' && !(await confirm(t`Send ${naming(names)} to the Recycle Bin?`, t`Confirm Delete`))) return
  await change(async () => {
    const { left } = await post<{ left: string[] }>('/recycle', paths(names))
    changed(dir)
    void loadBin()
    const rest = left.map(basename)
    if (rest.length && (await confirm(t`The Recycle Bin can't take ${naming(rest)}, because of the disk.\n\nDelete permanently instead? This can't be undone.`, t`Confirm Delete`, t`Delete`, 'warning'))) await job('/files/delete', paths(rest))
  }, dir)
}
const ids = (list: Recycled[]) => ({ ids: list.map((x) => x.id) })
export async function restore(list: Recycled[]) {
  await change(() => post('/recycle/restore', ids(list)), ...list.map((x) => parent(x.path)))
  await loadBin()
}
/** Deletes things in the Recycle Bin, or empties it. */
export async function forget(list: Recycled[], all = false) {
  if (!list.length || !(all ? await confirm(t`Permanently delete everything in the Recycle Bin?\n\nThis can't be undone.`, t`Empty Recycle Bin`, t`Delete`, 'warning') : await sure(list.map((x) => basename(x.path))))) return
  await change(() => job('/recycle/delete', ids(list)))
  await loadBin()
}
export const emptyItem = (): MenuItem => ({ label: t`Empty Recycle Bin...`, disabled: !bin.items.length, run: () => forget(bin.items, true) })
export function copy(paths: string[], cut: boolean) {
  if (paths.length) Object.assign(clipboard, { paths, cut })
}
export async function paste(dest: string) {
  if (!clipboard.paths.length) return
  const paths = [...clipboard.paths], cut = clipboard.cut
  if (cut) clipboard.paths = []
  await change(() => job(cut ? '/files/move' : '/files/copy', { paths, dest }), dest, ...paths.map(parent))
}
/** Makes shortcuts, which are small files. */
export const makeShortcuts = (list: string[], dest: string) =>
  change(() => post('/files/shortcut', { dest, shortcuts: list.map((to) => ({ to, name: shortcutName(to) })) }), dest)
export const shortcutName = (to: string) => t`Shortcut to ${/^https?:/.test(to) ? to.replace(/^https?:\/+|\/+$/g, '').replace(/\//g, ' ') : to === '/' ? t`Root folder` : basename(to)}`
export async function newShortcut(dir: string) {
  const to = (await prompt(t`Path of a file or folder on the server, or a web address:`, t`New Shortcut`))?.trim()
  if (to) await makeShortcuts([to.startsWith('/') ? to.replace(/(.)\/+$/, '$1') : /^https?:\/\//.test(to) ? to : 'https://' + to], dir)
}

/** Unpacks an archive. If the folder can't be changed, or with ask, another one is chosen first. */
export async function extract(path: string, ask = false) {
  const dir = parent(path), here = writable(dir)
  if (ask || !here) return void open('folder', { start: here ? dir : '', done: (dest: string) => unpack(path, dest) })
  await unpack(path, dir)
}
const unpack = (path: string, dest: string) => change(() => job('/files/extract', { path, dest }), dest)
export const compress = (paths: string[], dest: string, name: string, format: string) => change(() => job('/files/compress', { paths, dest, name, format }), dest)

export const transfer = (paths: string[], dest: string, op: 'move' | 'copy' | 'link') =>
  op === 'link' ? makeShortcuts(paths, dest) : change(() => job('/files/' + op, { paths, dest }), dest, ...paths.map(parent))

export async function upload(dest: string, found: Upload[] | Promise<Upload[]>) {
  const files = await found
  if (!files.length) return
  const real = files.filter((f) => f.file)
  const folders = foldersOf(files)
  const title = real.length || !folders.length ? (real.length === 1 ? t`Uploading 1 file` : t`Uploading ${real.length} files`) : folders.length === 1 ? t`Uploading 1 folder` : t`Uploading ${folders.length} folders`
  const total = real.reduce((n, f) => n + f.file!.size, 0) || 1
  await watched(title, async (task) => {
    let sent = 0
    let failed = 0
    busy.uploads++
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
    busy.uploads--
    finish(task, failed ? t`${failed} of ${real.length + folders.length} could not be uploaded.` : undefined)
    return !failed
  }, true)
  changed(dest)
}
let input: HTMLInputElement
/** Asks for files, or for a folder, of this computer. */
export function pickUpload(dest: string, folder: boolean) {
  input = document.createElement('input')
  Object.assign(input, { type: 'file', multiple: !folder, webkitdirectory: folder, onchange: () => upload(dest, picked(input)).catch((e) => showError(e, t`Upload`)) })
  input.click()
}
