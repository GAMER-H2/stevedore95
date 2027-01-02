import type { User } from './types'

export const session = $state({
  ready: false, setup: false, online: true, serverName: '',
  /** The server has a password from before there were user names. */
  loggedIn: false,
  /** Just logged in, rather than having come back to the page. */
  fresh: false,
  user: null as User | null,
  /** Set while the whole server restarts or switches off, or Stevedore95 is updated. */
  leaving: '' as '' | 'reboot' | 'poweroff' | 'update',
  /** Another tab of this browser has the windows now. */
  elsewhere: false,
  /** What an update is doing. */
  step: '',
  /** Shows the start-up screen. */
  booting: false,
})

export const isAdmin = () => session.user?.role === 'owner' || session.user?.role === 'admin'
