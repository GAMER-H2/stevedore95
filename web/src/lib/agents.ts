// Shared by the parts of Agents: names, menus and what a conversation can be opened with.
import { api, get, post, q } from './api'
import { confirm, prompt, showError } from './dialogs.svelte'
import { basename } from './format'
import { t, tr } from './i18n'
import { follow } from './jobs.svelte'
import { openSettings } from './programs'
import { isAdmin, session } from './session.svelte'
import type { Access, Agent, Agents, JobView, Thread } from './types'
import type { MenuItem } from '../ui/menu.svelte'
import { open, openOnce } from './windows/wm.svelte'

export const accessNames: Record<Access, string> = { sandbox: t`Sandbox`, ask: t`Ask first`, full: t`Full access` }
export const efforts: [string, string][] = [['', t`Usual`], ['low', t`Low`], ['medium', t`Medium`], ['high', t`High`], ['xhigh', t`Very high`], ['max', t`Highest`]]
export const stateNames: Record<Thread['state'], string> = { idle: t`Finished`, working: t`Working...`, waiting: t`Waiting for you`, failed: t`Failed`, stopped: t`Stopped` }
export const placeOf = (x: Thread) => (x.server ? t`This server` : x.folder ? basename(x.folder) : t`Own folder`)
export const busy = (x: Thread) => x.state === 'working' || x.state === 'waiting'

export const mayUse = () => isAdmin() || !!session.user?.agents
/** For the menus of folders. */
export const agentItem = (folder: string): MenuItem[] => (mayUse() ? [{ label: t`Agents`, run: () => Object.assign(openOnce('agents').props, { thread: '', folder }) }] : [])

/** Does something with a conversation. Resolves to true if it worked. */
export async function act(x: Thread, op: string, body: object = {}): Promise<boolean> {
  try {
    await post(`/agents/threads/${x.id}/${op}`, body)
    return true
  } catch (e) {
    showError(e, x.title)
    return false
  }
}
export const edit = (x: Thread, change: object) => api('PUT', `/agents/threads/${x.id}`, change).then(() => true, (e) => (showError(e, x.title), false))

/** The local models at an address that isn't in Settings. */
export const modelsAt = (address: string) => get<Agent['models']>('/agents/models?address=' + q(address))

/** Which server with local models a conversation uses. */
export function serverMenu(x: Thread, o: Agents): MenuItem[] {
  const move = async (modelServer: string, models: Agent['models']) => {
    const model = !models.length || models.some((m) => m.id === x.model) ? x.model : models[0]!.id
    await edit(x, { modelServer, model })
  }
  const ask = async () => {
    const to = (await prompt(t`Address of the local models for this conversation:`, t`Local Models`, x.modelServer || o.modelServer))?.trim()
    if (to) await modelsAt(to).then((list) => move(to, list), (e) => showError(e, t`Local Models`))
  }
  return [
    { label: t`Another Address...`, run: ask },
    { label: t`Use the One in Settings`, disabled: !x.modelServer, run: () => move('', o.agents.find((a) => a.id === 'local')?.models ?? []) },
    null,
    { label: t`Settings`, run: () => openSettings('apps', 'agents') },
  ]
}

export async function setup(what: string): Promise<boolean> {
  try {
    return await follow(await post<JobView>(`/agents/setup/${what}`))
  } catch (e) {
    showError(e, t`Agents`)
    return false
  }
}
const terminal = (what: string, title: string, id = '', args = {}) => open('terminal', { kind: 'agent', id, args: { do: what, ...args } }, { title })
export const signIn = (a: Agent, sandbox: boolean) => terminal('login', t`Sign in to ${a.name}`, '', { agent: a.id, ...(sandbox && { sandbox: '1' }) })

/** Programs on the user's own computer open a folder of the server over SSH. */
function editors(x: Thread, account: string): MenuItem[] {
  const host = location.hostname.replace(/[[\]]/g, ''), at = `${q(account)}@${host.includes(':') ? `[${host}]` : host}`, path = x.work.split('/').map(q).join('/')
  const go = (url: string) => () => void (location.href = url)
  return [
    { label: 'VS Code', run: go(`vscode://vscode-remote/ssh-remote+${at}${path}?windowId=_blank`) },
    { label: 'Cursor', run: go(`cursor://vscode-remote/ssh-remote+${at}${path}?windowId=_blank`) },
    { label: 'Zed', run: go(`zed://ssh/${at}${path}`) },
  ]
}
export function openWith(x: Thread, o: Agents): MenuItem[] {
  const program = x.agent === 'claude' ? 'Claude Code' : 'Codex', idle = !busy(x)
  return [
    { label: t`Terminal`, disabled: !idle, run: () => terminal('shell', `${x.title} - ${t`Terminal`}`, x.id) },
    { label: t`${program} in Terminal`, disabled: !idle, run: () => terminal('resume', `${x.title} - ${program}`, x.id) },
    ...(isAdmin() || x.work === x.folder ? [{ label: t`File Explorer`, run: () => open('explorer', { path: x.work }, { title: x.work, icon: 'folder' }) }] : []),
    // What an agent in a sandbox wrote could run by itself in these, so its work has to be merged first.
    ...(isAdmin() && x.access !== 'sandbox' ? [null, ...editors(x, o.account)] : []),
    ...(isAdmin() && o.t3 && (x.access !== 'sandbox' || x.branch) ? [null, { label: 'T3 Code...', disabled: !idle, run: async () => (await confirm(t`Start a thread in T3 Code that goes on with this work?\n\nIt gets the last request and answer, and the changes that are in a commit.`, 'T3 Code', t`Start`)) && act(x, 't3') }] : []),
  ]
}

export function threadMenu(x: Thread, o: Agents, show: () => void, changed: () => unknown): MenuItem[] {
  const stop = busy(x) && x.part ? [{ label: t`Stop`, run: async () => (await act(x, 'stop'), changed()) }] : []
  if (!x.mine) {
    const leave = async () => {
      if (!(await confirm(t`Take ${x.title} out of your list? ${x.owner} can share it with you again.`, t`Leave Conversation`, t`Leave`))) return
      await api('DELETE', `/agents/threads/${x.id}/shared`).catch((e) => showError(e, x.title))
      changed()
    }
    return [{ label: t`Open`, bold: true, run: show }, ...stop, null, { label: t`Leave...`, run: leave }]
  }
  const rename = async () => {
    const title = await prompt(t`New name:`, t`Rename`, x.title)
    if (title && (await edit(x, { title }))) changed()
  }
  const remove = async () => {
    const copy = x.branch ? '\n\n' + t`Its copy of the project is deleted too. Work that wasn't merged, pushed or saved as a branch is lost.` : x.server || x.folder ? '' : '\n\n' + t`Its folder with everything in it is deleted too.`
    if (!(await confirm(t`Delete ${x.title}?` + copy, t`Delete Conversation`, t`Delete`, 'warning'))) return
    await api('DELETE', `/agents/threads/${x.id}`).catch((e) => showError(e, x.title))
    changed()
  }
  return [
    { label: t`Open`, bold: true, run: show },
    ...stop,
    null,
    ...(o.people.length ? [{ label: t`Share...`, run: () => open('shareThread', { x, people: o.people, done: changed }) }] : []),
    { label: t`Rename...`, run: rename },
    { label: x.archived ? t`Take Out of Archive` : t`Archive`, disabled: busy(x), run: async () => (await edit(x, { archived: !x.archived }), changed()) },
    { label: t`Delete...`, run: remove },
  ]
}

const verbs: Record<string, string> = { command: t`Command`, edit: t`Edit`, read: t`Read`, search: t`Search`, web: t`Web`, agent: t`Helper`, plan: t`Plan`, question: t`Question` }
export const verb = (tool = '') => verbs[tool] ?? tool
export const modelName = (a: Agent | undefined, id: string) => a?.models.find((m) => m.id === id)?.name ?? (id || t`Usual`)
export const nameOf = (a: Agent) => tr(a.name)
