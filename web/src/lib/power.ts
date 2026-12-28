import { t } from './i18n'
import { get, post, setToken } from './api'
import { alert, choose, showError } from './dialogs.svelte'
import { newTask, watch } from './jobs.svelte'
import { reload } from './reload'
import { session } from './session.svelte'
import { play } from './sounds.svelte'
import { server } from './state.svelte'
import type { JobView, Updates } from './types'
import { wm } from './windows/wm.svelte'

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
  const b = await choose(t`This affects the whole server, and every app running on it.`, t`Shut Down Server`, [t`Restart`, t`Shut down`, t`Cancel`], 'shutdown')
  if (b !== t`Restart` && b !== t`Shut down`) return
  const action = b === t`Restart` ? 'reboot' : 'poweroff'
  await post('/power', { action }).then(() => (play('exit'), (session.leaving = action)), showError)
}

/** Installs the new version of Stevedore95, and loads the page again when it runs. */
export async function update(before: string, next: string) {
  const back = async (text: string) => {
    session.leaving = ''
    await alert(text, t`Updater`, 'warning')
  }
  try {
    const job = await post<JobView>('/updater/install')
    play('exit')
    Object.assign(session, { leaving: 'update', step: t`Downloading Stevedore95 ${next}...` })
    const task = newTask('', true)
    if (!(await watch(job, task))) return await back(task.error)
    session.step = t`Restarting Stevedore95...`
    let u: Updates | undefined
    // Long enough for a version that has to be undone.
    for (const end = Date.now() + 60_000; Date.now() < end; ) {
      await new Promise((r) => setTimeout(r, 2000))
      u = await get<Updates>('/updater').catch(() => undefined)
      if (u && u.version !== before) {
        if (reload(true)) return
        break
      }
      if (u?.failed) return await back(t`${u.failed} didn't start, so ${u.version} was put back. Your settings are unchanged.`)
    }
    await back(u && u.version !== before ? t`Stevedore95 is now ${u.version}. There is too much unsaved text to keep: save it, then reload this page.` : t`Stevedore95 is taking long to restart. Reload this page in a minute.`)
  } catch (e) {
    session.leaving = ''
    showError(e, t`Updater`)
  }
}
