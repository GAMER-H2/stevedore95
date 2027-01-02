import { t } from './i18n'

export interface WebLink { url?: string; scheme?: string; host?: string; port?: number; path?: string }
/** One of the web pages of an app; see internal/docker/pages.go. */
export interface WebPage extends WebLink { key: string; name?: string }
export interface Shortcut { title?: string; icon?: string; hidden?: boolean; open?: string; page?: string; pages?: { key: string; name?: string; url?: string; hidden?: boolean }[] }
export interface Container {
  id: string; name: string; image: string; state: string; status: string; health?: string; stack?: string; service?: string
  title: string; icon?: string; web?: WebLink; /** The key of the default page, which is web. */ page?: string; pages: WebPage[]; ports: string[]; hidden: boolean; update: boolean
  /** Where its page opens; without it, as in the settings. */
  open?: 'window' | 'tab'
}
/** What can be changed about a container without writing a compose file; see internal/docker/setup.go. */
export interface AppSetup {
  image: string; command: string; hostname: string; network: string; privileged: boolean; capabilities: string[]; memory: number; cpus: number; shares: number
  ports: { host: string; container: string; protocol: string; from?: number }[]
  volumes: { source: string; target: string; readOnly: boolean; from?: number }[]
  env: { key: string; value: string; from?: number }[]
  devices: { host: string; container: string; from?: number }[]
}
export interface HubImage { name: string; description: string; stars: number; pulls: number; official: boolean }
export interface Stack {
  name: string; title: string; icon?: string; dir: string; files: string[]; managed: boolean; inStacks: boolean
  state: 'running' | 'partial' | 'stopped' | 'down'; update: boolean; containers: Container[]
}
export interface Manifest {
  id: string; name: string; version: string; author?: string; description?: string; website?: string; icon?: string; words?: string
  translations?: Record<string, { name?: string; description?: string }>
  window?: { page: string; width?: number; height?: number; fixed?: boolean }; terminal?: string; graphical?: string; opens?: string[]
  theme?: { css?: string; icons?: string; title?: string; preview?: string; background?: string; startMenu?: string; windows?: string; base?: string }
  install?: string; uninstall?: string; service?: { command: string; port?: boolean }; root?: boolean; users?: 'admin' | 'all'
}
export interface InstalledProgram extends Manifest { source: string; installed: string; /** Of its service. */ state: string }
/** A theme as the desktop uses it. The addresses are of this server. */
export interface ThemeView extends Manifest { builtin: boolean; source: string; preview: string; css: string[]; icons: Record<string, string>; title: string; background: string; startMenu: '95' | 'xp' | '7'; windows: '95' | 'xp' | '7' }
export interface ProgramLook {
  token: string; manifest: Manifest; source: string; packages: string[]; scripts: { name: 'install' | 'uninstall'; text: string }[]; account: string
  /** The installed version, and where it came from if that is another address. */
  current: string; other: string
}
export interface Settings {
  serverName: string; stacksDir: string; mediaDir: string; terminalUser: string; hideNonWeb: boolean
  /** Empty is Windows 95. */
  theme: string
  background: string; pattern: string; clock24: boolean; clockSeconds: boolean; clockDate: string; otherZone: string
  /** Empty follows the browser. */
  language: string
  windowDrag: 'theme' | 'frame' | 'full'; tiling: boolean; keepProgress: boolean; keys: Record<string, string>
  wallpaper: string; wallpaperFit: 'fill' | 'fit' | 'stretch' | 'tile' | 'centre'; wallpaperSound: boolean
  saver: string; saverWhen: 'always' | 'idle'; saverMinutes: number
  /** A file for each event; '' was silenced on purpose. */
  sounds: Record<string, string> | null; mute: boolean; volume: number
  messagesOff: boolean; messagesPush: boolean; messagesForMe: boolean; messagesNoAgents: boolean; messagesCompact: boolean; messagesDays: number; nameColour: string
  pins: string[]
  /** Icons of the desktop's own programs that aren't on it. */
  hiddenIcons: string[]
  /** Programs for files by the ending of their name; see lib/opening.ts. */
  openWith: Record<string, string>
  /** Where agents find local models. */
  modelServer: string
  /** How long the Recycle Bin keeps items; -1 is for ever. */
  recycleDays: number
  /** Windows close together with the browser. */
  endSessions: boolean
  /** How long they stay otherwise; -1 is until somebody ends them. */
  sessionDays: number
  /** Docker apps open in windows of the desktop. */
  appWindows: boolean
}
export interface Shelved { name: string; size: number }
export interface Sample { time: number; cpu: number; memUsed: number; memTotal: number; down: number; up: number; temp?: number }
export interface Stats extends Sample {
  diskUsed: number; diskTotal: number; swapUsed: number; swapTotal: number; load: number; uptime: number; zone: string; offset: number; power: Power; started: number; alerts: number; messages: number
  updates: { checked: boolean; release: string; programs: number; packages: number; security: number; reboot: boolean } | null
}
export interface Power { action?: 'reboot' | 'poweroff' | 'service'; at?: number }
export interface Folder { path: string; write: boolean }
export interface User { id: string; name: string; role: 'owner' | 'admin' | 'user'; folders: Folder[]; runApps: boolean; agents: boolean; /** A data: address, or empty. */ picture: string }
export const roleNames = { owner: t`Owner`, admin: t`Admin`, user: t`Limited user` }
export interface Usage { id: string; name: string; cpu: number; mem: number; procs: number; down: number; up: number; read: number; write: number; error?: string }
export interface Process { pid: number; name: string; user: string; cpu: number; mem: number; command: string; container?: string; started: number; kernel: boolean }
/** The windows of a user in one browser; see internal/server/live.go. */
export interface SessionView { id: string; user: string; userName: string; name: string; seen: string; here: boolean; running: string[]; shells: number; current: boolean; may: boolean; unsaved: string[] }
export interface JobView { id: string; title: string; status: 'running' | 'done' | 'failed'; error?: string; log: string; started: string; next: number; canStop: boolean }
export interface Input { key: string; label: string; type: 'text' | 'password' | 'port' | 'path'; default: string; help?: string }
export interface StoreApp {
  id: string; title: string; icon: string; category: string; tagline: string; description: string; website: string; notes?: string
  inputs: Input[]; images: string[]; compose: string
}
export interface FileEntry {
  name: string; dir: boolean
  /** Of a shortcut: where it leads, a path or a web address. */
  link?: string
  /** Of a shortcut that is a .desktop file. */
  via?: 'folder' | 'file' | 'web'
  /** A shortcut to something that isn't there. */
  gone?: boolean
  /** It has no ending that tells its kind, but holds text. */
  text?: boolean
  size: number; mode: string; owner: string; modTime: string
}
/** A file in Notepad; see internal/files/text.go. */
export interface TextFile { path: string; content: string; version: string; encoding?: string; /** Which piece it is, if it can only be looked at. */ part?: { at: number; size: number; step: number; raw: boolean } }
export interface Recycled { id: string; path: string; time: string; dir: boolean; size: number }
export interface Listing { path: string; entries: FileEntry[]; total: number; free: number }
export interface Device {
  path: string; name: string; type: string; size: number; fstype?: string; label?: string; uuid?: string; model?: string; serial?: string
  bus?: string; ssd: boolean; readOnly: boolean; mounts: string[]; total: number; used: number; free: number; atBoot: boolean
  pool?: string; locked?: string; array?: string; leftover: boolean; children: Device[]
}
export interface Branch { path: string; mode: string; total: number; free: number; mounted: boolean }
export interface Pool {
  name: string; mountpoint: string; branches: Branch[]; policy: string; minFree: string; options: string
  mounted: boolean; atBoot: boolean; managed: boolean; total: number; used: number; free: number
}
export interface RaidArray {
  name: string; level: string; device: Device; state: string; slots: number; active: number; disks: { path: string; state: string }[]; busy?: string; percent: number
}
export interface Zpool { name: string; size: number; used: number; free: number; health: string }
export interface Overview {
  disks: Device[]; pools: Pool[]; arrays: RaidArray[]; zfs: Zpool[]; parity: Parity | null
  /** Folders that should have a disk mounted, but don't. */
  missing: string[]
  hasMergerfs: boolean; hasSmart: boolean; hasMdadm: boolean; hasSnapraid: boolean
  /** The owner allowed operations that erase disks. */
  erasing: boolean
  warning?: string
}
export interface NetworkLink { name: string; wifi: boolean; connected: boolean; address?: string; prefix?: number; gateway?: string; dns: string[]; main: boolean; dynamic: boolean; change: boolean }
export interface AddressChange { address: string; until: string; applied: boolean; token: string }
export interface NetworkStatus {
  /** Why there is no internet. */
  problem?: 'cable' | 'address' | 'internet' | 'dns'
  links: NetworkLink[]; wifi?: 'ready' | 'missing'; change?: AddressChange
  /** Why a new address was taken back: "time" if nobody confirmed it. */
  undone?: string
}
export interface WifiNetwork { name: string; signal: number; secure: boolean }
export interface BasicsItem { id: string; done: boolean; why?: string; online: boolean }
export interface Basics { items: BasicsItem[]; zone: string; host: string; unused?: number; used?: number }
export interface Schedule { every: 'hour' | 'day' | 'week' | 'month' | 'never'; hour: number; minute: number; weekday: number; day: number }
export interface Run { started: string; finished: string; status: '' | 'running' | 'done' | 'partial' | 'failed' | 'waiting' | 'interrupted' | 'blocked'; message: string }
export interface ParityDisk { name: string; path: string; was?: string }
export interface Parity { data: ParityDisk[]; parity: ParityDisk[]; schedule: Schedule; maxGone: number; scrub: boolean; sync: Run; scrubbed: Run; success: string; damaged: boolean }
export interface Changes { added: number; removed: number; updated: number; moved: number; copied: number; restored: number }
export interface Share { name: string; path: string; readOnly: boolean; guest: '' | 'read' | 'write'; for?: string }
export interface ShareView extends Share { access: string; users: { name: string; access: string; ready: boolean }[] }
export interface Sharing { shares: ShareView[]; ready: boolean; nameOK: boolean; installed?: boolean; running?: boolean; taken?: string; blocked?: boolean; /** Instant Mount for Linux, if it is on. */ sftp?: { port: string; blocked: boolean } }
export interface Pc {
  id: string; name: string; system: 'mac' | 'windows' | 'linux'; path: string; limitGB: number; login: string; password: string; warnDays: number
  added: string; used: number; last: string; share: string; connected: boolean; missing: boolean
}
export interface Backup {
  id: string; name: string; sources: string[]; exclude: string[]; dest: string; remote?: { host: string; port: number; user: string }
  versions: boolean; keep: number; schedule: Schedule; paused: boolean; eject: boolean; mount: string; last: Run; success: string; added: string; sameDisk: boolean; here: boolean
}
export interface Alert { id: string; level: 'warning' | 'error'; title: string; text: string; since: string; dismissed: boolean }
export interface Notify { ntfy: string; smtpHost: string; smtpPort: number; smtpUser: string; smtpPassword: string; from: string; to: string; quiet: boolean }
export interface Health { passed: boolean | null; temp: number; hours: number; reallocated: number; pending: number; nvme: boolean; worn: number; errors: number; message?: string; verdict: string; reason: string }
export interface Clashes { files: number; same: number; examples: string[]; shared: string[]; partial: boolean }
export interface Release { version: string; notes: string; page: string; published: string; newer: boolean }
export interface SystemPackage { name: string; from?: string; to: string; security: boolean }
/** What the server is. */
export interface ServerInfo { system: Record<string, string | number>; version: string; root: boolean; docker?: Record<string, string | number>; dockerError?: string }
/** Another version of a program or theme that was added. */
export interface ProgramUpdate { id: string; name: string; from: string; to: string }
export interface Updates {
  version: string; package: string; failed: string; release: Release | null; releaseAt: string;
  manager: string; managers: string[]; command: string; packages: SystemPackage[]; packagesAt: string; programs: ProgramUpdate[]; agents: { id: string; name: string; from: string; to: string }[]; programsAt: string; reboot: boolean; upgrading: boolean; appsAt: string; every: number
}

export type AgentID = 'claude' | 'codex' | 'local'
export type Access = 'sandbox' | 'ask' | 'full'
export interface Agent { id: AgentID; name: string; /** Empty if it isn't installed. */ version: string; signedIn: { sandbox: boolean; server: boolean }; models: { id: string; name: string }[] }
export interface Thread {
  id: string; title: string; agent: AgentID; model: string; effort: string; access: Access; /** Only if it differs from the settings. */ modelServer?: string; server: boolean; folder: string; work: string; branch?: string; session: string
  state: 'idle' | 'working' | 'waiting' | 'failed' | 'stopped'; queue?: string[]; archived: boolean; created: string; updated: string
  shared?: { user: string; part: boolean }[]; queueBy?: string[]
  /** For this user: whether it is theirs, or else whose, and whether they can write in it. */
  mine: boolean; owner?: string; part: boolean
}
export interface AgentItem {
  n: number; /** Who wrote it, if that isn't the owner. */ by?: string; kind: 'user' | 'text' | 'tool' | 'note' | 'error'; text: string; tool?: string; output?: string; state?: 'running' | 'ask' | 'done' | 'failed' | 'refused' | ''
  asked?: { reason?: string; questions?: { text: string; options: string[] | null; many: boolean }[] }
}
export interface Agents { agents: Agent[]; docker: boolean; sandbox: boolean; account: string; /** Only for admins. */ modelServer: string; t3: boolean; threads: Thread[]; /** Others it can be shared with. */ people: { id: string; name: string; admin: boolean }[] }
export interface AgentChanges { git: boolean; branch: string; into: string; open: number; commits: number; diff: string; cut: boolean; remote: boolean; request: string }
