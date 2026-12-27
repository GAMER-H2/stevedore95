// The programs that come with Stevedore95, for the Start menu, search and the taskbar.
import type { IconName } from '../ui/icons'
import { showError } from './dialogs.svelte'
import { isAdmin } from './session.svelte'
import { saveSettings, server } from './state.svelte'
import type { MenuItem } from '../ui/menu.svelte'
import { open, openOnce } from './wm.svelte'

export interface Program { id: string; label: string; icon: IconName; run: () => unknown; admin?: boolean; words?: string }

const all: Program[] = [
  { id: 'ie', label: 'Internet Explorer', icon: 'ie', run: () => openOnce('browser'), admin: true, words: 'app store add install programs web' },
  { id: 'files', label: 'File Explorer', icon: 'folder', run: () => open('explorer', { path: '/' }, { title: '/', icon: 'folder' }), admin: true, words: 'folders documents' },
  { id: 'computer', label: 'My Computer', icon: 'computer', run: () => open('explorer'), words: 'disks drives storage files' },
  { id: 'sharing', label: 'File Sharing', icon: 'share', run: () => openOnce('sharing'), words: 'smb samba network shared folders nas windows mac' },
  { id: 'backups', label: 'Backups', icon: 'backup', run: () => openOnce('backups'), admin: true, words: 'backup restore time machine kopia copy schedule computers' },
  { id: 'protect', label: 'Disk Protection', icon: 'shield', run: () => openOnce('protect'), admin: true, words: 'raid snapraid parity mirror redundancy failed disk' },
  { id: 'setup', label: 'Storage Setup Wizard', icon: 'pool', run: () => openOnce('setup'), admin: true, words: 'disks nas merge mergerfs pool format new disk' },
  { id: 'alerts', label: 'Alerts', icon: 'warning', run: () => openOnce('alerts'), admin: true, words: 'notifications warnings email phone ntfy smart health' },
  { id: 'updater', label: 'Updater', icon: 'update', run: () => openOnce('updater'), admin: true, words: 'update upgrade check new version packages apt nala docker images' },
  { id: 'terminal', label: 'Terminal', icon: 'terminal', run: () => open('terminal', { kind: 'host' }), admin: true, words: 'shell bash command prompt console ssh dos' },
  { id: 'tasks', label: 'Task Manager', icon: 'tasks', run: () => openOnce('tasks'), words: 'processes apps end kill' },
  { id: 'monitor', label: 'System Monitor', icon: 'monitor', run: () => openOnce('monitor'), words: 'cpu ram memory network temperature performance stats' },
  { id: 'settings', label: 'Settings', icon: 'settings', run: () => openOnce('settings'), words: 'control panel options preferences' },
  { id: 'notepad', label: 'Notepad', icon: 'notepad', run: () => open('notepad'), admin: true, words: 'text editor new file write' },
  { id: 'calendar', label: 'Calendar', icon: 'calendar', run: () => openOnce('calendar'), words: 'date time clock month year day time zone world' },
  { id: 'mines', label: 'Minesweeper', icon: 'mines', run: () => open('mines'), words: 'game play' },
]
export const programs = () => all.filter((p) => !p.admin || isAdmin())
export const program = (id: string) => programs().find((p) => p.id === id)!

/** Shows a page of Settings, also when the window is already open. */
export const openSettings = (tab: string) => void (openOnce('settings').props.tab = tab)

export const pins = () => (server.settings?.pins ?? []).flatMap((id) => programs().filter((p) => p.id === id))
const save = (list: string[]) => saveSettings({ ...server.settings!, pins: list }).catch(showError)
const ids = () => server.settings?.pins ?? []

export const pinItem = (id: string): MenuItem =>
  ids().includes(id) ? { label: 'Unpin from Taskbar', run: () => save(ids().filter((x) => x !== id)) } : { label: 'Pin to Taskbar', run: () => save([...ids(), id]) }

export function pinMenu(p: Program): MenuItem[] {
  const shown = pins().map((x) => x.id), at = shown.indexOf(p.id)
  const swap = (step: number) => {
    const list = [...ids()], a = list.indexOf(p.id), b = list.indexOf(shown[at + step]!)
    ;[list[a], list[b]] = [list[b]!, list[a]!]
    save(list)
  }
  return [
    { label: 'Open', bold: true, run: p.run },
    null,
    { label: 'Move Left', disabled: at <= 0, run: () => swap(-1) },
    { label: 'Move Right', disabled: at >= shown.length - 1, run: () => swap(1) },
    pinItem(p.id),
  ]
}
