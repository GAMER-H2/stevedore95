// The menu of files and folders, in File Explorer and on the desktop.
import { agentItem } from './agents'
import { download, post } from './api'
import { clipboard } from './clipboard.svelte'
import { alert, showError } from './dialogs.svelte'
import { copy, extract, folderIn, folderWindow, makeShortcuts, paste, remove, writable } from './files.svelte'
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
import type { MenuItem } from '../ui/menu.svelte'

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

const openTerminal = (dir: string): MenuItem[] => (isAdmin() ? [{ label: t`Open in Terminal`, run: () => open('terminal', { kind: 'host', args: { dir } }, { title: t`${dir} - Terminal` }) }] : [])
const copyLocation = (...paths: string[]): MenuItem => ({ label: t`Copy Location`, run: () => toClipboard(paths.join('\n')) })
/** For a folder that is open, or in a list of places. */
export const placeItems = (dir: string): MenuItem[] => [...openTerminal(dir), copyLocation(dir)]

/** The menu of the chosen files. The first one was clicked. */
export function fileMenu(dir: string, list: FileEntry[], can: boolean, others: FileEntry[], does: { open: () => unknown; rename: () => unknown; tab?: (path: string) => void }): MenuItem[] {
  const e = list[0]!, one = list.length === 1, p = join(dir, e.name), folder = folderIn(dir, e)
  const paths = list.map((x) => join(dir, x.name)), choose = { label: t`Open With...`, disabled: !one, run: () => openWith(dir, e, others) }
  return [
    ...(unknown(e) ? [{ ...choose, bold: true }] : [{ label: t`Open`, bold: true, disabled: !one, run: does.open }, ...(one && !e.dir && !e.via && !e.gone ? [choose] : [])]),
    ...(one && e.link && e.via !== 'web' && !e.gone ? [{ label: t`Open File Location`, run: () => folderWindow(parent(e.link!)) }] : []),
    ...(one && e.dir && does.tab ? [{ label: t`Open in New Tab`, run: () => does.tab!(p) }, { label: t`Open in New Window`, run: () => folderWindow(p) }] : []),
    ...(one ? openTerminal(folder ?? dir) : []),
    ...(one && !e.dir && isArchive(e.name) ? [...(can ? [{ label: t`Extract Here`, run: () => extract(p) }] : []), { label: t`Extract to...`, run: () => extract(p, true) }] : []),
    { label: e.dir ? t`Download as Zip` : t`Download`, disabled: !one || !!e.gone, run: () => download(p).catch(showError) },
    ...(one && !e.dir && canBeWallpaper(e.name) ? [{ label: t`Set as Wallpaper`, run: () => setWallpaper(p) }] : []),
    null,
    { label: t`Cut`, disabled: !can, run: () => copy(paths, true) },
    { label: t`Copy`, run: () => copy(paths, false) },
    copyLocation(...paths),
    ...(one && folder ? [{ label: t`Paste into Folder`, disabled: !writable(folder) || !clipboard.paths.length, run: () => paste(folder) }] : []),
    null,
    { label: t`Compress...`, disabled: !can, run: () => open('compress', { dir, names: list.map((x) => x.name) }) },
    { label: t`Create Shortcut`, disabled: !can, run: () => makeShortcuts(paths, dir) },
    { label: t`Delete`, disabled: !can, run: () => remove(dir, list.map((x) => x.name)) },
    { label: t`Rename`, disabled: !one || !can, run: does.rename },
    ...(one && e.dir && (isAdmin() || mountItem(p).length) ? [null, ...mountItem(p)] : []),
    ...(isAdmin() && one && e.dir ? [{ label: t`Share...`, run: () => open('share', { path: p }) }, { label: t`Back Up...`, run: () => open('backup', { source: p, name: e.name, done: () => {} }) }] : []),
    ...(can && one && e.dir ? agentItem(p) : []),
    { label: t`Properties`, disabled: !one, run: () => info(dir, e) },
  ]
}
