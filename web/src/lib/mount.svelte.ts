// Instant Mount: a folder of the server opens in the file manager of the computer in front of it. The browser hands a
// link to the system, so nothing has to be installed there. That is smb:// for a Mac, and sftp:// for Linux, where
// shortcuts don't work over SMB.
import { get, post } from './api'
import { password, showError } from './dialogs.svelte'
import { t } from './i18n'
import { basename } from './format'
import { sftpLink, smbLink } from './pc'
import { isAdmin, session } from './session.svelte'
import type { Sharing } from './types'
import { open, openOnce } from './windows/wm.svelte'
import type { MenuItem } from '../ui/menu.svelte'

/** What this computer runs, if Instant Mount works on it. iPads say they are Macs. */
export const system = /Android|CrOS/.test(navigator.userAgent) ? '' : /^Mac/.test(navigator.platform) && navigator.maxTouchPoints < 2 ? 'mac' : /^Linux/.test(navigator.platform) ? 'linux' : ''

const QUIET = 's95-mount-quiet'
let hidden = $state(localStorage.getItem(QUIET) === '1')
/** Whether the window with help stays away. */
export const quiet = { get: () => hidden, set: (on: boolean) => ((hidden = on), on ? localStorage.setItem(QUIET, '1') : localStorage.removeItem(QUIET)) }

/** File sharing has logins of its own, made from the Stevedore95 password. True if it worked. */
export async function setLogin(): Promise<boolean> {
  const pw = await password(t`Type your Stevedore95 password. Shared folders will then accept your user name with this password.`, t`Set Up File Sharing`)
  return !!pw && post('/shares/password', { password: pw }).then(() => true, (e) => (showError(e, t`File Sharing`), false))
}

/** Opens a share, or a folder in it, on this computer. */
export async function openShare(share: string, rest: string, ready: boolean) {
  if (!ready && !(await setLogin())) return
  go(rest.split('/').pop() || share, smbLink(location.hostname, share, session.user!.name, rest))
}
function go(name: string, url: string) {
  if (!quiet.get()) open('instant', { name, url })
  location.href = url
}

export async function mount(path: string) {
  try {
    if (system === 'linux') {
      const { port, blocked } = await post<{ port: string; blocked: boolean }>('/shares/mount', { path, system })
      return void (blocked ? openOnce('sharing') : go(basename(path), sftpLink(location.hostname, port, session.user!.name, path)))
    }
    if (isAdmin()) {
      const s = await get<Sharing>('/shares')
      if (!s.installed || s.blocked || (s.taken && !s.running)) return void openOnce('sharing') // it says what is missing
    }
    const m = await post<{ share: string; rest: string; ready: boolean }>('/shares/mount', { path, system })
    await openShare(m.share, m.rest, m.ready)
  } catch (e) {
    showError(e, t`Instant Mount`)
  }
}
export const mountItem = (path: string): MenuItem[] => (system ? [{ label: t`Instant Mount`, run: () => mount(path) }] : [])
