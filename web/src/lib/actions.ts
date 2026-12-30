// Things you can do to containers and apps, shared by the desktop, menus and Settings.
import { submenu, type MenuItem } from '../ui/menu.svelte'
import { t } from './i18n'
import { api, post, q } from './api'
import { alert, confirm, confirmCheck, showError } from './dialogs.svelte'
import { webUrl } from './format'
import { follow } from './jobs.svelte'
import { isAdmin, session } from './session.svelte'
import { refreshApps, server } from './state.svelte'
import type { Container, JobView, Stack, WebPage } from './types'
import { open, openOnce } from './windows/wm.svelte'

const usual = (c: Container) => c.open || (server.settings?.appWindows ? 'window' : 'tab')

export async function launch(c: Container, where = usual(c), page?: WebPage) {
  if (c.state !== 'running') {
    if (!isAdmin() && !session.user?.runApps) return void alert(t`${c.title} isn't running. Ask an admin to start it.`, c.title, 'warning')
    if (await confirm(t`${c.title} isn't running. Start it now?`, c.title)) await containerAction(c, 'start')
    return
  }
  const url = webUrl(c, location.hostname.includes(':') ? `[${location.hostname.replace(/[[\]]/g, '')}]` : location.hostname, page)
  if (url && where === 'window') view(c, page?.key ?? c.page)
  else if (url) window.open(url, '_blank', 'noopener')
  else if (isAdmin()) properties(c)
  else alert(t`${c.title} doesn't have a web page.`, c.title)
}

/** What a page of an app is called. */
export function pageName(c: Container, p: WebPage) {
  const at = p.url ? p.url.replace(/^https?:\/\//, '').replace(/\/$/, '') : t`Port ${p.port}`
  return !p.name ? at : c.pages.some((x) => x.key !== p.key && x.name === p.name) ? `${p.name} (${at})` : p.name
}
/** A page of the app in a window of the desktop. */
function view(c: Container, page?: string) {
  const p = c.pages.find((x) => x.key === page)
  openOnce('appPage', { name: c.name, page, id: `${c.name}/${page}` }, { title: p && page !== c.page ? `${c.title} - ${pageName(c, p)}` : c.title, image: c.icon }, 'id')
}
const properties = (c: Container) => openOnce('properties', { name: c.name }, { title: t`${c.title} Properties` }, 'name')
export const logs = (c: Container) => open('terminal', { kind: 'logs', id: c.id }, { title: t`${c.title} - Log` })
export const shell = (c: Container) => open('terminal', { kind: 'exec', id: c.id }, { title: t`${c.title} - Terminal` })
export const editStack = (name: string) => openOnce('compose', { name }, { title: t`${name} - Compose Editor` }, 'name')
export const stackOf = (c: Container) => server.stacks.find((s) => s.name === c.stack)

export async function containerAction(c: Container, action: 'start' | 'stop' | 'restart' | 'remove') {
  try {
    await post(`/containers/${q(c.id)}/${action}`)
  } catch (e) {
    showError(e, c.title)
  }
  await refreshApps().catch(() => {})
}

async function removeContainer(c: Container) {
  const ok = await confirm(t`Delete the container ${c.name}?\n\nIt isn't part of a compose app, so Stevedore95 can't recreate it.`, t`Confirm Delete`, t`Delete`, 'warning')
  if (ok) await containerAction(c, 'remove')
}

export async function stackAction(s: Stack, action: 'up' | 'stop' | 'restart' | 'down'): Promise<boolean> {
  try {
    return await follow(await post<JobView>(`/stacks/${q(s.name)}/${action}`))
  } catch (e) {
    showError(e, s.title)
    return false
  }
}

async function removeStack(s: Stack) {
  let files = false
  if (s.inStacks) {
    const r = await confirmCheck(t`Remove ${s.title}?\n\nIts containers will be deleted. Its folder ${s.dir} is kept, so you can start it again later.`,
      t`Remove App`, t`Remove`, t`Also delete the app's folder, settings and Docker volumes`)
    if (!r.ok) return
    files = r.checked
    if (files && !(await confirm(t`This permanently deletes everything in\n${s.dir}\nand the app's Docker volumes. Files in other folders, such as your media, are not touched.`, t`Are you sure?`, t`Delete everything`, 'warning'))) return
  } else if (!(await confirm(t`Remove ${s.title}?\n\nIts containers will be deleted. Its compose file in ${s.dir} is kept.`, t`Remove App`, t`Remove`, 'warning'))) return
  try {
    await follow(await api<JobView>('DELETE', `/stacks/${q(s.name)}${files ? '?files=1' : ''}`))
  } catch (e) {
    showError(e, s.title)
  }
}

// --- menus

export function containerMenu(c: Container): MenuItem[] {
  const up = c.state === 'running'
  const stack = stackOf(c)
  const more = c.pages.filter((p) => p.key !== c.page)
  const run = isAdmin() || !!session.user?.runApps
  return [
    { label: t`Open`, bold: true, run: () => launch(c) },
    usual(c) === 'window'
      ? { label: t`Open in Browser`, disabled: !up || !c.web, run: () => launch(c, 'tab') }
      : { label: t`Open in Viewer`, disabled: !up || !c.web, run: () => launch(c, 'window') },
    ...submenu(t`Other Pages`, more.map((p) => ({ label: pageName(c, p), disabled: !up, run: () => launch(c, usual(c), p) }))),
    null,
    up ? { label: t`Stop`, disabled: !run, run: () => containerAction(c, 'stop') } : { label: t`Start`, disabled: !run, run: () => containerAction(c, 'start') },
    { label: t`Restart`, disabled: !up || !run, run: () => containerAction(c, 'restart') },
    ...(isAdmin() ? adminItems(c, up, stack) : []),
  ]
}

function adminItems(c: Container, up: boolean, stack?: Stack): MenuItem[] {
  return [
    null,
    ...submenu(t`Manage`, [
      { label: t`View Log`, run: () => logs(c) },
      { label: t`Open Terminal`, disabled: !up, run: () => shell(c) },
      { label: t`Edit Compose File`, disabled: !stack?.managed, run: () => stack && editStack(stack.name) },
      { label: t`Update...`, disabled: !stack?.managed, run: () => openOnce('updater') },
    ]),
    { label: t`Remove...`, disabled: !!stack && !stack.managed, run: () => (stack ? removeStack(stack) : removeContainer(c)) },
    { label: t`Properties`, run: () => properties(c) },
  ]
}

export const stackMenu = (s: Stack): MenuItem[] => [
  { label: s.state === 'running' ? t`Restart` : t`Start`, disabled: !s.managed, run: () => stackAction(s, s.state === 'running' ? 'restart' : 'up') },
  { label: t`Stop`, disabled: !s.managed || s.state === 'down' || s.state === 'stopped', run: () => stackAction(s, 'stop') },
  null,
  { label: t`Edit Compose File`, disabled: !s.managed, run: () => editStack(s.name) },
  { label: t`Open Folder`, disabled: !s.managed, run: () => open('explorer', { path: s.dir }) },
  { label: t`Update...`, disabled: !s.managed, run: () => openOnce('updater') },
  null,
  { label: t`Remove...`, disabled: !s.managed, run: () => removeStack(s) },
  { label: t`Properties`, disabled: !s.containers.length, run: () => properties(s.containers.find((c) => c.web) ?? s.containers[0]!) },
]
