import { ApiError, get } from './api'
import { showError } from './dialogs.svelte'
import { tr } from './i18n'
import { play } from './sounds.svelte'
import { refreshApps } from './state.svelte'
import type { JobView } from './types'
import { close, open, type Win } from './windows/wm.svelte'

/** A long operation shown in a progress window. It keeps going if the window is closed. */
export interface Task {
  title: string
  status: 'running' | 'done' | 'failed'
  error: string
  log: string
  progress: number | null // null when the length isn't known
  started: number
  id?: string // on the server
  canStop?: boolean
  silent?: boolean
}

export function newTask(title: string, hidden = false): Task {
  const t = $state<Task>({ title, status: 'running', error: '', log: '', progress: null, started: Date.now() })
  if (!hidden) open('job', { task: t }, { title })
  return t
}

/** Follows a job again that was there when the browser was closed. Resolves to false if the server doesn't know it any more. */
export async function resume(id: string, task: Task): Promise<boolean> {
  const job = await get<JobView>(`/jobs/${id}`).catch((e: ApiError) => e.status === 404 ? null : ({ id } as JobView))
  if (!job) return false
  task.started = Date.parse(job.started) || task.started
  await watch(job, task)
  return true
}

/** Ends a task. A long one makes a sound, as you may have looked away. */
export function finish(t: Task, error?: string) {
  t.error = error ?? ''
  t.status = error === undefined ? 'done' : 'failed'
  if (t.silent) return
  if (error !== undefined) play('error')
  else if (Date.now() - t.started > 3000) play('done')
}

/** Follows a server job to its end. Resolves to true if it worked. */
export const follow = (job: JobView) => watch(job, newTask(tr(job.title)))
/** Like follow, but its window only opens if it takes a while, and closes by itself if it worked. */
export function quiet(job: JobView) {
  const task = newTask(tr(job.title), true)
  return brief(task, watch(job, task))
}
/** Shows a hidden task in that way. With log, what went wrong is in there. */
export async function brief(task: Task, work: Promise<boolean>, log = false): Promise<boolean> {
  let win: Win | undefined
  const timer = setTimeout(() => (win = open('job', { task, brief: true }, { title: task.title })), 1500)
  const ok = await work
  clearTimeout(timer)
  if (ok && win) void close(win)
  else if (!ok && !win && log) open('job', { task }, { title: task.title })
  else if (!ok && !win) showError(task.error, task.title)
  return ok
}
export async function watch(job: JobView, t: Task): Promise<boolean> {
  let from = 0
  let misses = 0
  let wait = 75 // short ones are over soon
  for (;;) {
    try {
      const v = await get<JobView>(`/jobs/${job.id}?from=${from}`)
      misses = 0
      from = v.next
      t.id = v.id
      t.canStop = v.canStop
      if (v.log) t.log = (t.log + v.log).slice(-300_000)
      if (v.status !== 'running') {
        finish(t, v.status === 'failed' ? tr(v.error ?? '') : undefined)
        await refreshApps().catch(() => {})
        return v.status === 'done'
      }
    } catch (e) {
      // Ride out a short network drop, but not a job that no longer exists.
      if ((e as ApiError).status !== 0 || ++misses > 60) {
        finish(t, (e as Error).message)
        return false
      }
    }
    await new Promise((r) => setTimeout(r, (wait = Math.min(600, wait * 2))))
  }
}
