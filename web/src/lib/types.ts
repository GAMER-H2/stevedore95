export interface WebLink { url?: string; scheme?: string; host?: string; port?: number; path?: string }
export interface Container {
  id: string; name: string; image: string; state: string; status: string; health?: string; stack?: string; service?: string
  title: string; icon?: string; web?: WebLink; ports: string[]; hidden: boolean; update: boolean
}
export interface Stack {
  name: string; title: string; icon?: string; dir: string; files: string[]; managed: boolean; inStacks: boolean
  state: 'running' | 'partial' | 'stopped' | 'down'; update: boolean; containers: Container[]
}
export interface Settings {
  serverName: string; stacksDir: string; mediaDir: string; terminalUser: string; hideNonWeb: boolean
  background: string; pattern: string; clock24: boolean
  windowDrag: 'outline' | 'full'; tiling: boolean; keys: Record<string, string>
  wallpaper: string; wallpaperFit: 'fill' | 'fit' | 'stretch' | 'tile' | 'centre'; wallpaperSound: boolean
  saver: string; saverWhen: 'always' | 'idle'; saverMinutes: number
  /** A file for each event; '' was silenced on purpose. */
  sounds: Record<string, string> | null; mute: boolean; volume: number
  pins: string[]
}
export interface Shelved { name: string; size: number }
export interface Sample { time: number; cpu: number; memUsed: number; memTotal: number; down: number; up: number; temp?: number }
export interface Stats extends Sample {
  diskUsed: number; diskTotal: number; swapUsed: number; swapTotal: number; load: number; uptime: number; zone: string; offset: number; power: Power; started: number
}
export interface Power { action?: 'reboot' | 'poweroff' | 'service'; at?: number }
export interface Folder { path: string; write: boolean }
export interface User { id: string; name: string; role: 'owner' | 'admin' | 'user'; folders: Folder[]; runApps: boolean }
export const roleNames = { owner: 'Owner', admin: 'Admin', user: 'Limited user' }
export interface Usage { id: string; name: string; cpu: number; mem: number; procs: number; down: number; up: number; read: number; write: number; error?: string }
export interface Process { pid: number; name: string; user: string; cpu: number; mem: number; command: string; container?: string; started: number; kernel: boolean }
export interface JobView { id: string; title: string; status: 'running' | 'done' | 'failed'; error?: string; log: string; next: number }
export interface Input { key: string; label: string; type: 'text' | 'password' | 'port' | 'path'; default: string; help?: string }
export interface StoreApp {
  id: string; title: string; icon: string; category: string; tagline: string; description: string; website: string; notes?: string
  inputs: Input[]; images: string[]; compose: string
}
export interface FileEntry { name: string; dir: boolean; link?: string; size: number; mode: string; owner: string; modTime: string }
export interface Listing { path: string; entries: FileEntry[]; total: number; free: number }
export interface Device {
  path: string; name: string; type: string; size: number; fstype?: string; label?: string; uuid?: string; model?: string; serial?: string
  bus?: string; ssd: boolean; readOnly: boolean; mounts: string[]; total: number; used: number; free: number; atBoot: boolean
  pool?: string; locked?: string; children: Device[]
}
export interface Branch { path: string; mode: string; total: number; free: number; mounted: boolean }
export interface Pool {
  name: string; mountpoint: string; branches: Branch[]; policy: string; minFree: string; options: string
  mounted: boolean; atBoot: boolean; managed: boolean; total: number; used: number; free: number
}
export interface Overview { disks: Device[]; pools: Pool[]; hasMergerfs: boolean; hasSmart: boolean; canChange: boolean; warning?: string }
export interface Health { passed: boolean | null; temp: number; hours: number; reallocated: number; pending: number; message?: string }
