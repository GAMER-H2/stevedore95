// Every kind of window: its title, icon and size (at 100%, with the frame of Windows 95). To add one, give it a line
// here and its component a line in src/apps/index.ts.
import type { IconName } from '../../ui/icons'
import { t } from '../i18n'

interface AppWindow {
  title: string
  icon: IconName
  w: number
  h: number
  /** Its size can't be changed. */
  fixed?: boolean
  /** It comes back when the page is loaded again. Others are dialogs in the middle of something. */
  lasting?: boolean
}

const table = {
  explorer: { title: t`My Computer`, icon: 'computer', w: 720, h: 480, lasting: true },
  terminal: { title: t`Terminal`, icon: 'terminal', w: 680, h: 420, lasting: true },
  settings: { title: t`Settings`, icon: 'settings', w: 800, h: 600, lasting: true },
  browser: { title: t`Internet Explorer`, icon: 'ie', w: 860, h: 600, lasting: true },
  notepad: { title: t`Notepad`, icon: 'notepad', w: 700, h: 500, lasting: true },
  openWith: { title: t`Open With`, icon: 'file', w: 340, h: 330, fixed: true },
  compress: { title: t`Compress`, icon: 'archive', w: 340, h: 170, fixed: true },
  preview: { title: t`Preview`, icon: 'picture', w: 720, h: 540, lasting: true },
  properties: { title: t`Properties`, icon: 'crate', w: 500, h: 510, lasting: true },
  compose: { title: t`Compose Editor`, icon: 'notepad', w: 700, h: 540, lasting: true },
  tasks: { title: t`Task Manager`, icon: 'tasks', w: 680, h: 600, lasting: true },
  account: { title: t`User`, icon: 'user', w: 440, h: 460, fixed: true },
  picker: { title: t`Open`, icon: 'folder', w: 420, h: 400, fixed: true },
  mines: { title: t`Minesweeper`, icon: 'mines', w: 208, h: 300, fixed: true, lasting: true },
  job: { title: t`Working...`, icon: 'settings', w: 460, h: 300 },
  appUpdates: { title: t`Update Apps`, icon: 'update', w: 460, h: 400 },
  format: { title: t`Format`, icon: 'disk', w: 360, h: 390, fixed: true },
  mount: { title: t`Mount Disk`, icon: 'disk', w: 380, h: 250, fixed: true },
  pool: { title: t`Merged Drive Wizard`, icon: 'pool', w: 560, h: 450, fixed: true },
  folder: { title: t`Browse for Folder`, icon: 'folder', w: 360, h: 380, fixed: true },
  sharing: { title: t`File Sharing`, icon: 'share', w: 620, h: 420, lasting: true },
  share: { title: t`Share a Folder`, icon: 'share', w: 420, h: 400, fixed: true },
  instant: { title: t`Instant Mount`, icon: 'share', w: 460, h: 410, fixed: true },
  backups: { title: t`Backups`, icon: 'backup', w: 680, h: 440, lasting: true },
  backup: { title: t`New Backup`, icon: 'backup', w: 480, h: 560, fixed: true },
  restore: { title: t`Restore Files`, icon: 'backup', w: 420, h: 360, fixed: true },
  pc: { title: t`Add a Computer`, icon: 'computer', w: 520, h: 480, fixed: true },
  protect: { title: t`Disk Protection`, icon: 'shield', w: 620, h: 500, lasting: true },
  raid: { title: t`New RAID Array`, icon: 'shield', w: 480, h: 500, fixed: true },
  replace: { title: t`Replace a Disk`, icon: 'disk', w: 440, h: 340, fixed: true },
  storage: { title: t`Storage Setup Wizard`, icon: 'pool', w: 600, h: 480, fixed: true },
  welcome: { title: t`Setup Wizard`, icon: 'wizard', w: 640, h: 500, fixed: true },
  updater: { title: t`Updater`, icon: 'update', w: 560, h: 600, lasting: true },
  calendar: { title: t`Calendar`, icon: 'calendar', w: 372, h: 392, fixed: true, lasting: true },
  alerts: { title: t`Alerts`, icon: 'warning', w: 540, h: 420, lasting: true },
  installer: { title: t`Program Installer`, icon: 'installer', w: 420, h: 164, fixed: true },
  program: { title: t`Program`, icon: 'programs', w: 480, h: 360, lasting: true },
  viewerWindow: { title: t`Program`, icon: 'viewer', w: 480, h: 360 },
  appPage: { title: t`Program`, icon: 'viewer', w: 900, h: 640, lasting: true },
  agents: { title: t`Agents`, icon: 'agent', w: 820, h: 580, lasting: true },
  shareThread: { title: t`Share Conversation`, icon: 'share', w: 380, h: 340, fixed: true },
  messages: { title: t`Messages`, icon: 'messages', w: 760, h: 560, lasting: true },
  messageOptions: { title: t`Messages Settings`, icon: 'messages', w: 400, h: 475, fixed: true },
  viewer: { title: t`Viewer`, icon: 'viewer', w: 460, h: 320, lasting: true },
  health: { title: t`Disk Health`, icon: 'disk', w: 360, h: 300, fixed: true, lasting: true },
} satisfies Record<string, AppWindow>

export type AppName = keyof typeof table
export const appWindows: Record<AppName, AppWindow> = table
