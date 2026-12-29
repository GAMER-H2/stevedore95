// The programs that come with Stevedore95, for the Start menu, search and the taskbar.
import { api, get, q } from './api'
import { run } from './viewer/viewer.svelte'
import { language, t } from './i18n'
import type { IconName } from '../ui/icons'
import { alert, confirmCheck, showError } from './dialogs.svelte'
import { follow } from './jobs.svelte'
import { isAdmin, session } from './session.svelte'
import { refreshApps, saveSettings, server } from './state.svelte'
import type { InstalledProgram, JobView, Manifest } from './types'
import type { MenuItem } from '../ui/menu.svelte'
import { close, open, openOnce, wm } from './windows/wm.svelte'

export interface Program { id: string; label: string; icon: IconName; /** A picture instead of the icon. */ image?: string; run: () => unknown; admin?: boolean; /** Only for those who may use agents. */ agents?: boolean; words?: string }

// The words are English: that finds a program in every language.
const all: Program[] = [
  { id: 'ie', label: t`Internet Explorer`, icon: 'ie', run: () => openOnce('browser'), admin: true, words: 'internet explorer app store add install programs web' },
  { id: 'files', label: t`File Explorer`, icon: 'folder', run: () => open('explorer', { path: '/' }, { title: '/', icon: 'folder' }), admin: true, words: 'file explorer folders documents' },
  { id: 'computer', label: t`My Computer`, icon: 'computer', run: () => open('explorer'), words: 'my computer disks drives storage files' },
  { id: 'bin', label: t`Recycle Bin`, icon: 'bin', run: () => openOnce('bin'), words: 'recycle bin trash deleted files restore undelete' },
  { id: 'sharing', label: t`File Sharing`, icon: 'share', run: () => openOnce('sharing'), words: 'file sharing smb samba network shared folders nas windows mac' },
  { id: 'backups', label: t`Backups`, icon: 'backup', run: () => openOnce('backups'), admin: true, words: 'backups backup restore time machine kopia copy schedule computers' },
  { id: 'protect', label: t`Disk Protection`, icon: 'shield', run: () => openOnce('protect'), admin: true, words: 'disk protection raid snapraid parity mirror redundancy failed' },
  { id: 'welcome', label: t`Setup Wizard`, icon: 'wizard', run: () => openOnce('welcome'), admin: true, words: 'setup wizard welcome first start new server static ip fixed address wifi network internet timezone hostname ssh express' },
  { id: 'storage', label: t`Storage Setup Wizard`, icon: 'pool', run: () => openOnce('storage'), admin: true, words: 'storage setup wizard disks nas merge mergerfs pool format new disk' },
  { id: 'alerts', label: t`Alerts`, icon: 'warning', run: () => openOnce('alerts'), admin: true, words: 'alerts notifications warnings email phone ntfy smart health' },
  { id: 'updater', label: t`Updater`, icon: 'update', run: () => openOnce('updater'), admin: true, words: 'updater update upgrade check new version packages apt nala dnf zypper pacman docker images' },
  { id: 'terminal', label: t`Terminal`, icon: 'terminal', run: () => open('terminal', { kind: 'host' }), admin: true, words: 'terminal shell bash command prompt console ssh dos' },
  { id: 'tasks', label: t`Task Manager`, icon: 'tasks', run: () => openOnce('tasks'), words: 'task manager processes apps end kill system monitor cpu ram memory network temperature performance stats' },
  { id: 'settings', label: t`Settings`, icon: 'settings', run: () => openOnce('settings'), words: 'settings control panel options preferences' },
  { id: 'notepad', label: t`Notepad`, icon: 'notepad', run: () => open('notepad'), admin: true, words: 'notepad text editor new file write' },
  { id: 'calendar', label: t`Calendar`, icon: 'calendar', run: () => openOnce('calendar'), words: 'calendar date time clock month year day zone world' },
  { id: 'installer', label: t`Program Installer`, icon: 'installer', run: () => openOnce('installer'), admin: true, words: 'program installer run add install setup address github third party extra' },
  { id: 'viewer', label: t`Viewer`, icon: 'viewer', run: () => openOnce('viewer'), admin: true, words: 'viewer graphical programs gui x11 windows linux run xvfb sound pulseaudio' },
  { id: 'agents', label: t`Agents`, icon: 'agent', run: () => openOnce('agents'), agents: true, words: 'agents ai assistant claude codex openai anthropic chatgpt ollama local model chat code git' },
  { id: 'messages', label: t`Messages`, icon: 'messages', run: () => openOnce('messages'), words: 'messages chat talk channels threads users people messenger icq irc discord' },
  { id: 'mines', label: t`Minesweeper`, icon: 'mines', run: () => open('mines'), words: 'minesweeper game play' },
]
const text = (m: Manifest, what: 'name' | 'description') => m.translations?.[language]?.[what] || m.translations?.[language.split('-')[0]!]?.[what] || m[what] || ''
export const nameOf = (m: Manifest) => text(m, 'name')
export const aboutOf = (m: Manifest) => text(m, 'description')
/** For AppIcon. The version is there so that a new picture is loaded. */
export const imageOf = (p: InstalledProgram) => (p.icon ? `program:${p.id}@${p.version}` : undefined)

export async function startProgram(p: InstalledProgram) {
  const look = { title: nameOf(p), icon: 'programs' as const, image: imageOf(p) }
  if (p.window) {
    const { width = 480, height = 360, fixed = false } = p.window
    // The size is that of the page; this is the window around it.
    openOnce('program', { id: p.id }, { ...look, w: width + 6, h: height + 25, fixed }, 'id')
  } else if (p.terminal) open('terminal', { kind: 'program', id: p.id }, look)
  else if (p.graphical) await run(`/programs/${q(p.id)}/start`, {}, nameOf(p))
}
export const programLog = (p: InstalledProgram) =>
  get<{ log: string }>(`/programs/${q(p.id)}/log`).then((r) => alert(r.log.split('\n').slice(-25).join('\n').trim() || t`Nothing was written yet.`, t`${nameOf(p)} - Log`), showError)
export async function removeProgram(p: InstalledProgram) {
  const r = await confirmCheck(t`Remove ${nameOf(p)}?`, t`Remove Program`, t`Remove`, t`Also delete what it saved`)
  if (!r.ok) return
  try {
    for (const w of wm.windows.filter((w) => w.props.id === p.id && (w.app === 'program' || w.props.kind === 'program'))) await close(w)
    if (await follow(await api<JobView>('DELETE', `/programs/${q(p.id)}${r.checked ? '?data=1' : ''}`))) await refreshApps()
  } catch (e) {
    showError(e, nameOf(p))
  }
}
/** Those that others made, by the ID their pins have. */
const added = (): Program[] => server.programs.filter((p) => !p.theme).map((p) => ({ id: 'p:' + p.id, label: nameOf(p), icon: 'programs', image: imageOf(p), words: `${p.name} ${p.id} ${p.words ?? ''}`, run: () => startProgram(p) }))
export const isAdded = (p: Program) => p.id.startsWith('p:')

export const programs = () => [...all.filter((p) => isAdmin() || !p.admin && (!p.agents || session.user?.agents)), ...added()]
export const program = (id: string) => programs().find((p) => p.id === id)!

/** Shows a page of Settings, also when the window is already open. */
/** Opens Settings on one of its tabs, scrolled to a data-section in it. */
export const openSettings = (tab: string, section?: string) => void Object.assign(openOnce('settings').props, { tab, section })

/** Names that pins from before 1.0 have. */
const renamed: Record<string, string> = { monitor: 'tasks', guis: 'viewer', setup: 'storage' }
const ids = () => [...new Set((server.settings?.pins ?? []).map((id) => renamed[id] ?? id))]
export const pins = () => ids().flatMap((id) => programs().filter((p) => p.id === id))
const save = (list: string[]) => saveSettings({ ...server.settings!, pins: list }).catch(showError)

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
