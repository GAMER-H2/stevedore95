// Loading the page again, for a new version or another language, without losing the open windows.
import { choose } from './i18n'
import { session } from './session.svelte'
import { tabOf, useTab } from './live.svelte'
import { snapshot } from './windows/wm.svelte'

const KEY = 's95-windows'
export type Desk = ReturnType<typeof snapshot>
interface Kept { user?: string; boot: boolean; fresh: boolean; tab: string; desk: Desk }

/** boot shows the start-up screen after it. False if the windows, with their unsaved text, don't fit in the browser's memory. */
export function reload(boot = false): boolean {
  try {
    sessionStorage.setItem(KEY, JSON.stringify({ user: session.user?.id, boot, fresh: boot || session.fresh, tab: tabOf(), desk: snapshot() } satisfies Kept))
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

/** The windows from before, once. For the server, it is still the same page. */
export function restored(): Desk | null {
  const kept = read()
  sessionStorage.removeItem(KEY)
  if (!kept || kept.user !== session.user?.id) return null
  session.fresh ||= kept.fresh
  useTab(kept.tab)
  return kept.desk
}

/** Switches to the user's language, which needs the page to load again. True if it does. */
export const speak = (id: string): boolean => choose(id) && reload()
