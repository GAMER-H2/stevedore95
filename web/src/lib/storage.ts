// Shared by the storage windows: disks, sharing, backups and protection.
import { t } from './i18n'
import { post, put } from './api'
import { confirm, showError } from './dialogs.svelte'
import { date } from './format'
import { follow } from './jobs.svelte'
import type { Device, JobView, Overview, Run, Schedule } from './types'
import { open } from './windows/wm.svelte'

/** Starts a job on the server and shows it. Resolves to true if it worked. */
export async function job(path: string, body: object = {}, title = t`Storage`): Promise<boolean> {
  try {
    return await follow(await post<JobView>(path, body))
  } catch (e) {
    showError(e, title)
    return false
  }
}

export async function setErasing(on: boolean): Promise<boolean> {
  if (on && !(await confirm(t`Allow admins of this server to erase disks?\n\nThis is needed to format disks and to set up RAID. Each time, the name of the disk still has to be typed before anything is erased.\n\nThese features have only been tested on virtual disks. Keep a backup of anything you can't lose.`, t`Erasing Disks`, t`Allow`, 'warning'))) return false
  try {
    await put('/disks/erasing', { on })
    return true
  } catch (e) {
    showError(e, t`Erasing Disks`)
    return false
  }
}

export const browse = (done: (path: string) => void, start = '/mnt') => open('folder', { done, start })

const flat = (ds: Device[]): Device[] => ds.flatMap((d) => [d, ...flat(d.children)])
/** Every disk, partition and RAID volume. */
export const volumes = (o: Overview) => [...flat(o.disks), ...o.arrays.flatMap((a) => flat([a.device]))]
/** Mounted disks that aren't the system's. */
export const dataDisks = (o: Overview) => volumes(o).filter((d) => d.mounts.length && d.locked !== 'system disk')
/** Whole disks that may be erased. */
export const freeDisks = (o: Overview) => o.disks.filter((d) => !d.locked)
export const diskRef = (d: Device) => ({ device: d.path, size: d.size, serial: d.serial ?? '', uuid: d.uuid ?? '' })
/** Disks a filesystem-level name can't be made for twice: /mnt/disk1, /mnt/disk2... */
export function freeFolder(o: Overview, stem: string, taken: string[] = []): string {
  const used = new Set([...volumes(o).flatMap((d) => d.mounts), ...o.pools.map((p) => p.mountpoint), ...taken])
  for (let i = 1; ; i++) if (!used.has(`/mnt/${stem}${i}`)) return `/mnt/${stem}${i}`
}

export const weekdays = [t`Sunday`, t`Monday`, t`Tuesday`, t`Wednesday`, t`Thursday`, t`Friday`, t`Saturday`]
const two = (n: number) => String(n).padStart(2, '0')
export function when(s: Schedule): string {
  const at = `${two(s.hour)}:${two(s.minute)}`
  switch (s.every) {
    case 'hour': return t`Every hour at :${two(s.minute)}`
    case 'day': return t`Every day at ${at}`
    case 'week': return t`Every ${weekdays[s.weekday]} at ${at}`
    case 'month': return t`On day ${s.day} of every month at ${at}`
    default: return t`Only when started by hand`
  }
}

export const never = (iso: string) => !iso || iso.startsWith('0001')
const words = { '': t`Not run yet`, running: t`Running now`, done: t`Worked`, partial: t`Some files were left out`, failed: t`Failed`, waiting: t`Waiting for the disk`, interrupted: t`Interrupted`, blocked: t`Stopped for safety` }
export const outcome = (r: Run) => words[r.status] + (never(r.started) || r.status === 'running' || r.status === 'waiting' ? '' : `, ${date(r.started)}`)
/** 2027-01-03_040000 as a readable date. */
export const versionDate = (v: string) => date(v.replace(/_(\d\d)(\d\d)(\d\d)$/, 'T$1:$2:$3'))
