// The programs that come with Stevedore95, for the Start menu, search and the taskbar.
import { t } from './i18n'
import type { IconName } from '../ui/icons'
import { showError } from './dialogs.svelte'
import { isAdmin } from './session.svelte'
import { saveSettings, server } from './state.svelte'
import type { MenuItem } from '../ui/menu.svelte'
import { open, openOnce } from './wm.svelte'

export interface Program { id: string; label: string; icon: IconName; run: () => unknown; admin?: boolean; words?: string }

// The words are English: that finds a program in every language.
const all: Program[] = [
  { id: 'ie', label: t`Internet Explorer`, icon: 'ie', run: () => openOnce('browser'), admin: true, words: 'internet explorer app store add install programs web' },
  { id: 'files', label: t`File Explorer`, icon: 'folder', run: () => open('explorer', { path: '/' }, { title: '/', icon: 'folder' }), admin: true, words: 'file explorer folders documents' },
  { id: 'computer', label: t`My Computer`, icon: 'computer', run: () => open('explorer'), words: 'my computer disks drives storage files' },
  { id: 'sharing', label: t`File Sharing`, icon: 'share', run: () => openOnce('sharing'), words: 'file sharing smb samba network shared folders nas windows mac' },
  { id: 'backups', label: t`Backups`, icon: 'backup', run: () => openOnce('backups'), admin: true, words: 'backups backup restore time machine kopia copy schedule computers' },
  { id: 'protect', label: t`Disk Protection`, icon: 'shield', run: () => openOnce('protect'), admin: true, words: 'disk protection raid snapraid parity mirror redundancy failed' },
  { id: 'setup', label: t`Storage Setup Wizard`, icon: 'pool', run: () => openOnce('setup'), admin: true, words: 'storage setup wizard disks nas merge mergerfs pool format new disk' },
  { id: 'alerts', label: t`Alerts`, icon: 'warning', run: () => openOnce('alerts'), admin: true, words: 'alerts notifications warnings email phone ntfy smart health' },
  { id: 'updater', label: t`Updater`, icon: 'update', run: () => openOnce('updater'), admin: true, words: 'updater update upgrade check new version packages apt nala docker images' },
  { id: 'terminal', label: t`Terminal`, icon: 'terminal', run: () => open('terminal', { kind: 'host' }), admin: true, words: 'terminal shell bash command prompt console ssh dos' },
  { id: 'tasks', label: t`Task Manager`, icon: 'tasks', run: () => openOnce('tasks'), words: 'task manager processes apps end kill' },
  { id: 'monitor', label: t`System Monitor`, icon: 'monitor', run: () => openOnce('monitor'), words: 'system monitor cpu ram memory network temperature performance stats' },
  { id: 'settings', label: t`Settings`, icon: 'settings', run: () => openOnce('settings'), words: 'settings control panel options preferences' },
  { id: 'notepad', label: t`Notepad`, icon: 'notepad', run: () => open('notepad'), admin: true, words: 'notepad text editor new file write' },
  { id: 'calendar', label: t`Calendar`, icon: 'calendar', run: () => openOnce('calendar'), words: 'calendar date time clock month year day zone world' },
  { id: 'mines', label: t`Minesweeper`, icon: 'mines', run: () => open('mines'), words: 'minesweeper game play' },
]
export const programs = () => all.filter((p) => !p.admin || isAdmin())
export const program = (id: string) => programs().find((p) => p.id === id)!

/** Shows a page of Settings, also when the window is already open. */
export const openSettings = (tab: string) => void (openOnce('settings').props.tab = tab)

export const pins = () => (server.settings?.pins ?? []).flatMap((id) => programs().filter((p) => p.id === id))
const save = (list: string[]) => saveSettings({ ...server.settings!, pins: list }).catch(showError)
const ids = () => server.settings?.pins ?? []

export const pinItem = (id: string): MenuItem =>
  ids().includes(id) ? { label: t`Unpin from Taskbar`, run: () => save(ids().filter((x) => x !== id)) } : { label: t`Pin to Taskbar`, run: () => save([...ids(), id]) }

export function pinMenu(p: Program): MenuItem[] {
  const shown = pins().map((x) => x.id), at = shown.indexOf(p.id)
  const swap = (step: number) => {
    const list = [...ids()], a = list.indexOf(p.id), b = list.indexOf(shown[at + step]!)
    ;[list[a], list[b]] = [list[b]!, list[a]!]
    save(list)
  }
  return [
    { label: t`Open`, bold: true, run: p.run },
    null,
    { label: t`Move Left`, disabled: at <= 0, run: () => swap(-1) },
    { label: t`Move Right`, disabled: at >= shown.length - 1, run: () => swap(1) },
    pinItem(p.id),
  ]
}
