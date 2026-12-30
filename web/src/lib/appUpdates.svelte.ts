// Updating Docker apps, several at once, all in one window.
import { post, q } from './api'
import { newTask, watch, type Task } from './jobs.svelte'
import { play } from './sounds.svelte'
import type { JobView, Stack } from './types'
import { openOnce } from './windows/wm.svelte'

export interface AppUpdate { name: string; title: string; icon?: string; task: Task }
/** Those of the last time, or of now. */
export const updates = $state({ list: [] as AppUpdate[] })
const busy = () => updates.list.some((x) => x.task.status === 'running')
export const updating = (name: string) => updates.list.some((x) => x.name === name && x.task.status === 'running')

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
