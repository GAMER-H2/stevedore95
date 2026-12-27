import { post, setToken } from './api'
import { choose, showError } from './dialogs.svelte'
import { session } from './session.svelte'
import { play } from './sounds.svelte'
import { server } from './state.svelte'
import { wm } from './wm.svelte'

export async function logoff() {
  play('exit')
  await post('/logout').catch(() => {})
  setToken('')
  wm.windows = []
  wm.tree = null
  server.settings = null
  session.loggedIn = false
  session.user = null
}

export async function shutdown() {
  const b = await choose('This affects the whole server, and every app running on it.', 'Shut Down Server', ['Restart', 'Shut down', 'Cancel'], 'shutdown')
  if (b !== 'Restart' && b !== 'Shut down') return
  const action = b === 'Restart' ? 'reboot' : 'poweroff'
  await post('/power', { action }).then(() => (play('exit'), (session.leaving = action)), showError)
}
