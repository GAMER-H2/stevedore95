// Updating Docker apps, several at once, all in one window.
import { post, q } from './api'
import { newTask, resume, watch, type Task } from './jobs.svelte'
import { t } from './i18n'
import { play } from './sounds.svelte'
import type { JobView, Stack } from './types'
import { openOnce } from './windows/wm.svelte'

export interface AppUpdate { name: string; title: string; icon?: string; task: Task }
/** Those of the last time, or of now. */
export const updates = $state({ list: [] as AppUpdate[] })
const busy = () => updates.list.some((x) => x.task.status === 'running')
export const updating = (name: string) => updates.list.some((x) => x.name === name && x.task.status === 'running')

/** What to keep of them, and how to go on with that. */
export type KeptUpdate = Omit<AppUpdate, 'task'> & Pick<Task, 'id' | 'status' | 'error' | 'log'>
export const keepUpdates = (): { apps: KeptUpdate[] } | null =>
  updates.list.every((x) => x.task.id) && updates.list.length ? { apps: updates.list.map(({ task: { id, status, error, log }, ...x }) => ({ ...x, id, status, error, log: status === 'running' ? '' : log.slice(-5000) })) } : null
export function resumeUpdates(apps: KeptUpdate[]) {
  if (updates.list.length) return
  updates.list = apps.map(({ id, status, error, log, ...x }) => ({ ...x, task: Object.assign(newTask(x.title, true), { id, status, error, log, silent: true }) }))
  for (const { task } of updates.list) if (task.status === 'running') void resume(task.id!, task).then((known) => known || Object.assign(task, { status: 'failed', error: t`Stevedore95 was restarted in the meantime.` }))
}

/** Updates apps. Those that are chosen while others are being updated join them. */
export async function updateApps(stacks: Stack[]) {
  const more = stacks.filter((s) => !updating(s.name)), names = more.map((s) => s.name)
  if (!busy()) updates.list = []
  updates.list = [...updates.list.filter((x) => !names.includes(x.name)), ...more.map((s) => ({ name: s.name, title: s.title, icon: s.icon, task: newTask(s.title, true) }))]
  openOnce('appUpdates')
  await Promise.all(updates.list.filter((x) => names.includes(x.name)).map(async ({ name, task }) => {
    task.silent = true
    try {
      await watch(await post<JobView>(`/stacks/${q(name)}/update`), task)
    } catch (e) {
      Object.assign(task, { status: 'failed', error: (e as Error).message })
    }
  }))
  if (more.length && !busy()) play(updates.list.some((x) => x.task.status === 'failed') ? 'error' : 'done')
}
