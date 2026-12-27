import type { IconName } from '../ui/icons'
import { post } from './api'
import { refreshApps } from './state.svelte'
import type { Stats } from './types'

export type Kind = 'release' | 'apps' | 'packages'

/** Looks for updates of one kind. Returns what went wrong, if anything did. */
export async function check(kind: Kind): Promise<string> {
  try {
    if (kind !== 'apps') return await post(`/updater/${kind}`), ''
    const r = await post<{ container: string; error?: string }[]>('/updates')
    await refreshApps()
    const bad = r.filter((x) => x.error)
    return bad.length ? `Couldn't check ${bad.map((b) => b.container).join(', ')}: ${bad[0]!.error}` : ''
  } catch (e) {
    return (e as Error).message.replace(/^./, (c) => c.toUpperCase())
  }
}

/** The symbols in the taskbar and what they mean. */
export function symbols(u: NonNullable<Stats['updates']>, apps: number): { icons: IconName[]; text: string } {
  const icons: IconName[] = [], lines: string[] = []
  const add = (icon: IconName, line: string) => (icons.push(icon), lines.push(line))
  if (u.release) add('newSelf', `Stevedore95 ${u.release} is available`)
  if (apps) add('newApps', apps === 1 ? '1 app has an update' : `${apps} apps have updates`)
  if (u.packages) add(u.security ? 'newSecurity' : 'newSystem', `${u.packages} system ${u.packages === 1 ? 'package' : 'packages'} to upgrade${u.security ? `, ${u.security} for security` : ''}`)
  if (!icons.length) add(u.checked ? 'updated' : 'update', u.checked ? 'Everything is up to date' : 'Not checked for updates yet')
  if (u.reboot) lines.push('Restart the server to finish installing earlier updates')
  return { icons, text: lines.join('\n') }
}
