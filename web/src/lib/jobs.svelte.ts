import { ApiError, get } from './api'
import { refreshApps } from './state.svelte'
import type { JobView } from './types'
import { open } from './wm.svelte'

/** A long operation shown in a progress window. It keeps going if the window is closed. */
export interface Task {
  title: string
  status: 'running' | 'done' | 'failed'
  error: string
  log: string
  progress: number | null // null when the length isn't known
}

export function newTask(title: string): Task {
  const t = $state<Task>({ title, status: 'running', error: '', log: '', progress: null })
  open('job', { task: t }, { title })
  return t
}

/** Follows a server job to its end. Resolves to true if it worked. */
export async function follow(job: JobView): Promise<boolean> {
  const t = newTask(job.title)
  let from = 0
  let misses = 0
  for (;;) {
    try {
      const v = await get<JobView>(`/jobs/${job.id}?from=${from}`)
      misses = 0
      from = v.next
      if (v.log) t.log = (t.log + v.log).slice(-300_000)
      if (v.status !== 'running') {
        t.error = v.error ?? ''
        t.status = v.status
        await refreshApps().catch(() => {})
        return v.status === 'done'
      }
    } catch (e) {
      // Ride out a short network drop, but not a job that no longer exists.
      if ((e as ApiError).status !== 0 || ++misses > 60) {
        t.error = (e as Error).message
        t.status = 'failed'
        return false
      }
    }
    await new Promise((r) => setTimeout(r, 600))
  }
}
