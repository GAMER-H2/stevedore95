// What opens a file: a program of the desktop or an added one, by the ending of its name. Shortcuts lead elsewhere.
import { get, q } from './api'
import { confirm, showError } from './dialogs.svelte'
import { extract, folderWindow, titleOf, writable } from './files.svelte'
import { basename, join, parent } from './format'
import { t } from './i18n'
import { endingOf, nameFor, opener, usual } from './kinds'
import { kindOf } from './media'
import { imageOf, nameOf, startProgram } from './programs'
import { server } from './state.svelte'
import type { FileEntry, Listing, TextFile } from './types'
import { open } from './windows/wm.svelte'
import type { IconName } from '../ui/icons'

export interface Opener { id: string; label: string; icon: IconName; image?: string; open: () => unknown }
/** The programs a file can be opened with. */
export function openers(dir: string, e: FileEntry, others: FileEntry[]): Opener[] {
  const path = join(dir, e.name), ending = endingOf(nameFor(e))
  return [
    { id: 'notepad', label: t`Notepad`, icon: 'notepad', open: () => openText(path) },
    { id: 'preview', label: t`Preview`, icon: 'picture', open: () => open('preview', { path, files: others.filter((x) => !x.dir && !x.gone && (kindOf(x.name) || x.name === e.name)).map((x) => join(dir, x.name)) }, { title: e.name }) },
    { id: 'extract', label: t`Extract`, icon: 'archive', open: () => askExtract(path) },
    ...server.programs.filter((p) => p.opens?.some((x) => x === '*' || x === ending))
      .map((p) => ({ id: 'p:' + p.id, label: nameOf(p), icon: 'programs' as const, image: imageOf(p), open: () => startProgram(p, path) })),
  ]
}
async function askExtract(path: string) {
  if (!writable(parent(path)) || (await confirm(t`Extract ${basename(path)} into this folder?`, t`Extract`, t`Extract`))) await extract(path)
}

/** Opens a file. Preview can go through the others next to it. */
export async function openFile(dir: string, e: FileEntry, others: FileEntry[], hops = 0): Promise<unknown> {
  if (e.gone || hops > 8) return void showError(t`This shortcut leads to ${e.link}, which isn't there or can't be opened.`, titleOf(e))
  if (e.via === 'web') return void window.open(e.link, '_blank', 'noopener')
  if (e.via) return openPath(e.link!, hops + 1)
  const name = nameFor(e), ending = endingOf(name), all = openers(dir, e, others)
  const find = (id?: string) => all.find((x) => x.id === id)
  const with_ = find(opener(e)) ?? find(usual(name)) // the chosen one may be removed
  if (with_) return with_.open()
  // In very large folders, the server doesn't look into all of them.
  if (!ending && (await openText(join(dir, e.name), true))) return
  openWith(dir, e, others)
}
export const openWith = (dir: string, e: FileEntry, others: FileEntry[]) => open('openWith', { dir, e, others })

export const readText = (path: string, at?: number) => get<TextFile>(`/files/text?path=${q(path)}${at === undefined ? '' : '&at=' + at}`)
/** Opens a file in Notepad, unless only text will do and it isn't any. */
async function openText(path: string, only = false): Promise<boolean> {
  try {
    const file = await readText(path)
    if (only && file.part?.raw) return false
    open('notepad', file.part ? { part: file } : { path: file.path })
  } catch (err) {
    showError(err, t`Open`)
  }
  return true
}

/** Opens a file or folder that somebody linked to, with the rights of the user. */
export async function openPath(path: string, hops = 0): Promise<unknown> {
  path = path.replace(/(.)\/+$/, '$1')
  const folder = await get('/files?path=' + q(path)).then(() => true, () => false)
  if (folder) return void folderWindow(path)
  try {
    const list = (await get<Listing>('/files?path=' + q(parent(path)))).entries, e = list.find((x) => x.name === basename(path))
    if (!e) throw new Error(t`${path} doesn't exist any more.`)
    await openFile(parent(path), e, list, hops)
  } catch (e) {
    showError(e, t`Open`)
  }
}
