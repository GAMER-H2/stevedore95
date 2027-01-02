// What is inside each kind of window. Their titles and sizes are in lib/windows/apps.ts.
import type { Component } from 'svelte'
import type { AppName } from '../lib/windows/apps'
import Calendar from './accessories/Calendar.svelte'
import Mines from './accessories/Mines.svelte'
import Agents from './agents/Agents.svelte'
import ShareThread from './agents/ShareThread.svelte'
import Backup from './backups/Backup.svelte'
import Backups from './backups/Backups.svelte'
import OtherComputer from './backups/OtherComputer.svelte'
import Restore from './backups/Restore.svelte'
import Format from './disks/Format.svelte'
import Health from './disks/Health.svelte'
import Mount from './disks/Mount.svelte'
import Pool from './disks/Pool.svelte'
import Protection from './disks/Protection.svelte'
import Raid from './disks/Raid.svelte'
import Replace from './disks/Replace.svelte'
import StorageWizard from './disks/StorageWizard.svelte'
import Explorer from './files/Explorer.svelte'
import Compress from './files/Compress.svelte'
import FilePicker from './files/FilePicker.svelte'
import FolderPicker from './files/FolderPicker.svelte'
import Notepad from './files/Notepad.svelte'
import OpenWith from './files/OpenWith.svelte'
import Preview from './files/Preview.svelte'
import Messages from './messages/Messages.svelte'
import MessageOptions from './messages/Options.svelte'
import Installer from './programs/Installer.svelte'
import Program from './programs/Program.svelte'
import AppPage from './programs/AppPage.svelte'
import Viewer from './programs/Viewer.svelte'
import ViewerWindow from './programs/ViewerWindow.svelte'
import Account from './settings/Account.svelte'
import Settings from './settings/Settings.svelte'
import Instant from './sharing/Instant.svelte'
import Share from './sharing/Share.svelte'
import Sharing from './sharing/Sharing.svelte'
import Browser from './store/Browser.svelte'
import Compose from './store/Compose.svelte'
import Properties from './store/Properties.svelte'
import Alerts from './system/Alerts.svelte'
import AppUpdates from './system/AppUpdates.svelte'
import Job from './system/Job.svelte'
import Tasks from './system/Tasks.svelte'
import Updater from './system/Updater.svelte'
import Welcome from './welcome/Welcome.svelte'

export const contents: Record<Exclude<AppName, 'terminal'>, Component<any>> = {
  explorer: Explorer,
  settings: Settings,
  browser: Browser,
  notepad: Notepad,
  openWith: OpenWith,
  compress: Compress,
  preview: Preview,
  properties: Properties,
  compose: Compose,
  job: Job,
  appUpdates: AppUpdates,
  format: Format,
  mount: Mount,
  pool: Pool,
  health: Health,
  tasks: Tasks,
  account: Account,
  picker: FilePicker,
  mines: Mines,
  folder: FolderPicker,
  shareThread: ShareThread,
  messages: Messages,
  messageOptions: MessageOptions,
  sharing: Sharing,
  instant: Instant,
  share: Share,
  backups: Backups,
  backup: Backup,
  restore: Restore,
  pc: OtherComputer,
  protect: Protection,
  raid: Raid,
  replace: Replace,
  storage: StorageWizard,
  welcome: Welcome,
  alerts: Alerts,
  updater: Updater,
  calendar: Calendar,
  installer: Installer,
  program: Program,
  viewerWindow: ViewerWindow,
  viewer: Viewer,
  appPage: AppPage,
  agents: Agents,
}
/** xterm is large, so it only loads with the first terminal. */
export const terminal = () => import('./system/Terminal.svelte')
