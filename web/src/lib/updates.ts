import { t } from './i18n'
import type { IconName } from '../ui/icons'
import { post } from './api'
import { refreshApps } from './state.svelte'
import type { Stats } from './types'

export const kinds = ['release', 'apps', 'programs', 'packages'] as const
export type Kind = (typeof kinds)[number]

/** Looks for updates of one kind. Returns what went wrong, if anything did. */
export async function check(kind: Kind): Promise<string> {
  try {
    if (kind !== 'apps') return await post(`/updater/${kind}`), ''
    const r = await post<{ container: string; error?: string }[]>('/updates')
    await refreshApps()
    const bad = r.filter((x) => x.error)
    return bad.length ? t`Couldn't check ${bad.map((b) => b.container).join(', ')}: ${bad[0]!.error}` : ''
  } catch (e) {
    return (e as Error).message.replace(/^./, (c) => c.toUpperCase())
  }
}

/** Looks for all of them, from the menu of the taskbar. */
export const checkAll = () => kinds.forEach(check)

/** The symbols in the taskbar and what they mean. */
export function symbols(u: NonNullable<Stats['updates']>, apps: number): { icons: IconName[]; text: string } {
  const icons: IconName[] = [], lines: string[] = []
  const add = (icon: IconName, line: string) => (icons.includes(icon) || icons.push(icon), lines.push(line))
  if (u.release) add('newSelf', t`Stevedore95 ${u.release} is available`)
  if (apps) add('newApps', apps === 1 ? t`1 app has an update` : t`${apps} apps have updates`)
  if (u.programs) add('newApps', u.programs === 1 ? t`1 program or theme has an update` : t`${u.programs} programs and themes have updates`)
  if (u.packages) add(u.security ? 'newSecurity' : 'newSystem', u.security ? t`System packages to upgrade: ${u.packages}, ${u.security} of them for security` : t`System packages to upgrade: ${u.packages}`)
  if (!icons.length) add(u.checked ? 'updated' : 'update', u.checked ? t`Everything is up to date` : t`Not checked for updates yet`)
  if (u.reboot) lines.push(t`Restart the server to finish installing earlier updates`)
  return { icons, text: lines.join('\n') }
}
