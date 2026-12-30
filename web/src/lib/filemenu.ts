// The menu of files and folders, in File Explorer and on the desktop.
import { agentItem } from './agents'
import { download, post } from './api'
import { clipboard } from './clipboard.svelte'
import { alert, showError } from './dialogs.svelte'
import { copy, extract, folderIn, folderWindow, makeShortcuts, newFolder, newShortcut, paste, pickUpload, remove, writable } from './files.svelte'
import { bytes, date, join, parent } from './format'
import { locale, t } from './i18n'
import { canBeWallpaper } from './media'
import { mountItem } from './mount.svelte'
import { isArchive, unknown } from './kinds'
import { openWith } from './opening'
import { isAdmin } from './session.svelte'
import { saveSettings, server } from './state.svelte'
import type { FileEntry, Shelved } from './types'
import { open } from './windows/wm.svelte'
import { copy as toClipboard } from './viewer/viewer.svelte'
import { submenu, type MenuItem } from '../ui/menu.svelte'

async function setWallpaper(path: string) {
  try {
    const w = await post<Shelved>('/wallpapers/copy', { path })
    await saveSettings({ ...server.settings!, wallpaper: w.name })
  } catch (e) {
    showError(e, t`Wallpaper`)
  }
}
async function info(dir: string, e: FileEntry) {
  await alert(t`${join(dir, e.name)}\n\nType: ${e.link ? t`shortcut to ${e.link}` : e.dir ? t`folder` : t`file`}\nSize: ${e.dir ? '-' : t`${bytes(e.size)} (${e.size.toLocaleString(locale)} bytes)`}\nChanged: ${date(e.modTime)}\nOwner: ${e.owner}\nPermissions: ${e.mode}`, t`Properties`)
}

/** Ways to open a folder. The first ones differ from place to place. */
export const openIn = (dir: string, first: MenuItem[] = []): MenuItem[] =>
  submenu(t`Open in`, [...first, ...(isAdmin() ? [{ label: t`Terminal`, run: () => terminal(dir) }] : []), ...(writable(dir) ? agentItem(dir) : [])])
const terminal = (dir: string) => open('terminal', { kind: 'host', args: { dir } }, { title: t`${dir} - Terminal` })
export const copyLocation = (...paths: string[]): MenuItem => ({ label: t`Copy Location`, run: () => toClipboard(paths.join('\n')) })
/** What can be put into a folder that is open. */
export function intoItems(dir: string, can: boolean): MenuItem[] {
  const none = !can || !clipboard.paths.length
  return [
    { label: t`Paste`, disabled: none, run: () => paste(dir) },
    { label: t`Paste Shortcut`, disabled: none, run: () => makeShortcuts(clipboard.paths, dir) },
    null,
    ...submenu(t`New`, [
      { label: t`Folder...`, disabled: !can, run: () => newFolder(dir) },
      { label: t`Text File...`, disabled: !can, run: () => open('notepad', { dir }) },
      { label: t`Shortcut...`, disabled: !can, run: () => newShortcut(dir) },
    ]),
    ...submenu(t`Upload`, [
      { label: t`Files...`, disabled: !can, run: () => pickUpload(dir, false) },
      { label: t`Folder...`, disabled: !can, run: () => pickUpload(dir, true) },
    ]),
  ]
}

/** The menu of the chosen files. The first one was clicked. */
export function fileMenu(dir: string, list: FileEntry[], can: boolean, others: FileEntry[], does: { open: () => unknown; rename: () => unknown; tab?: (path: string) => void }): MenuItem[] {
  const e = list[0]!, one = list.length === 1, p = join(dir, e.name), folder = one ? folderIn(dir, e) : undefined
  const paths = list.map((x) => join(dir, x.name)), choose = { label: t`Open With...`, disabled: !one, run: () => openWith(dir, e, others) }
  return [
    ...(unknown(e) ? [{ ...choose, bold: true }] : [{ label: t`Open`, bold: true, disabled: !one, run: does.open }, ...(one && !e.dir && !e.via && !e.gone ? [choose] : [])]),
    ...(folder ? openIn(folder, [...(does.tab ? [{ label: t`New Tab`, run: () => does.tab!(folder) }] : []), { label: t`New Window`, run: () => folderWindow(folder) }]) : []),
    ...(one && e.link && e.via !== 'web' && !e.gone ? [{ label: t`Open File Location`, run: () => folderWindow(parent(e.link!)) }] : []),
    ...(one && !e.dir && isArchive(e.name) ? submenu(t`Extract`, [{ label: t`Here`, disabled: !can, run: () => extract(p) }, { label: t`To Another Folder...`, run: () => extract(p, true) }]) : []),
    null,
    { label: t`Cut`, disabled: !can, run: () => copy(paths, true) },
    { label: t`Copy`, run: () => copy(paths, false) },
    ...(folder ? [{ label: t`Paste into Folder`, disabled: !writable(folder) || !clipboard.paths.length, run: () => paste(folder) }] : []),
    null,
    { label: t`Delete`, disabled: !can, run: () => remove(dir, list.map((x) => x.name)) },
    { label: t`Rename`, disabled: !one || !can, run: does.rename },
    { label: e.dir ? t`Download as Zip` : t`Download`, disabled: !one || !!e.gone, run: () => download(p).catch(showError) },
    null,
    ...(one && e.dir ? submenu(t`Share`, [...mountItem(p), ...(isAdmin() ? [{ label: t`With Other Computers...`, run: () => open('share', { path: p }) }] : [])]) : []),
    ...submenu(t`More`, [
      copyLocation(...paths),
      { label: t`Create Shortcut`, disabled: !can, run: () => makeShortcuts(paths, dir) },
      { label: t`Compress...`, disabled: !can, run: () => open('compress', { dir, names: list.map((x) => x.name) }) },
      ...(one && !folder && isAdmin() ? [{ label: t`Open in Terminal`, run: () => terminal(dir) }] : []),
      ...(one && !e.dir && canBeWallpaper(e.name) ? [{ label: t`Set as Wallpaper`, run: () => setWallpaper(p) }] : []),
      ...(one && e.dir && isAdmin() ? [{ label: t`Back Up...`, run: () => open('backup', { source: p, name: e.name, done: () => {} }) }] : []),
    ]),
    { label: t`Properties`, disabled: !one, run: () => info(dir, e) },
  ]
}
