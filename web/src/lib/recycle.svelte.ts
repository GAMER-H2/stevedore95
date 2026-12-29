// What is in the Recycle Bin. Asking for it may wake disks, so that only happens when it can have changed.
import { get } from './api'
import type { Recycled } from './types'

/** Stands for the Recycle Bin where a folder can be: things can be dropped on it. */
export const BIN = 'bin:'
export const bin = $state({ items: [] as Recycled[], loaded: false, error: '' })
export async function loadBin() {
  try {
    const { items } = await get<{ items: Recycled[] }>('/recycle')
    Object.assign(bin, { items, loaded: true, error: '' })
  } catch (e) {
    bin.error = (e as Error).message
  }
}
