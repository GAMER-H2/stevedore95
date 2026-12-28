// Loading the page again, for a new version or another language, without losing the open windows.
import { choose } from './i18n'
import { session } from './session.svelte'
import { reopen, snapshot } from './windows/wm.svelte'

const KEY = 's95-windows'
interface Kept { user?: string; boot: boolean; fresh: boolean; desk: ReturnType<typeof snapshot> }

/** boot shows the start-up screen after it. False if the windows, with their unsaved text, don't fit in the browser's memory. */
export function reload(boot = false): boolean {
  try {
    sessionStorage.setItem(KEY, JSON.stringify({ user: session.user?.id, boot, fresh: boot || session.fresh, desk: snapshot() } satisfies Kept))
  } catch {
    return false
  }
  location.reload()
  return true
}

function read(): Kept | null {
  try {
    return JSON.parse(sessionStorage.getItem(KEY) ?? 'null')
  } catch {
    return null
  }
}
export const booting = () => !!read()?.boot

/** Opens the windows from before. */
export function restore() {
  const kept = read()
  sessionStorage.removeItem(KEY)
  if (!kept || kept.user !== session.user?.id) return
  session.fresh ||= kept.fresh
  reopen(kept.desk)
}

/** Switches to the user's language, which needs the page to load again. True if it does. */
export const speak = (id: string): boolean => choose(id) && reload()
