import type { User } from './types'

export const session = $state({
  ready: false, setup: false, online: true, serverName: '',
  /** The server has a password from before there were user names. */
  naming: false,
  loggedIn: false,
  /** Just logged in, rather than having come back to the page. */
  fresh: false,
  user: null as User | null,
  /** Set while the whole server restarts or switches off. */
  leaving: '' as '' | 'reboot' | 'poweroff',
})

export const isAdmin = () => session.user?.role === 'owner' || session.user?.role === 'admin'
