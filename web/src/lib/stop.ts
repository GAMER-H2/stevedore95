// Before everybody is cut off: by an update of Stevedore95, or when the server restarts or switches off. Other admins who
// have the desktop open have to agree (internal/server/leave.go).
import { get } from './api'
import { choose, hold } from './dialogs.svelte'
import { t } from './i18n'
import { live, send, type Asked } from './live.svelte'
import { session } from './session.svelte'

type What = Exclude<Asked['what'], ''>
export interface Consent { consent?: string; force?: boolean }
interface Affected { people: { name: string; role: string; where: string }[]; running: { name: string; where: string; what: string[]; mine: boolean }[]; ask: string[] }

export const titleOf = (what: What) => (what === 'update' ? t`Updater` : what === 'reboot' ? t`Restart Server` : t`Shut Down Server`)

/** Tells who would be cut off, and asks those who have a say. Null if it isn't to be done. */
export async function mayStop(what: What): Promise<Consent | null> {
  const a = await get<Affected>('/affected')
  if (!a.people.length && !a.running.length) return {}
  const role = (r: string) => (r === 'owner' ? t`Owner` : r === 'admin' ? t`Admin` : t`User`)
  const text = [
    ...(a.people.length ? [t`Other people have Stevedore95 open. If you continue, they are cut off:` + '\n' + a.people.map((p) => `- ${p.name}, ${role(p.role)}, ${p.where}`).join('\n')] : []),
    ...(a.running.length ? [t`These programs in terminals end:` + '\n' + a.running.map((r) => `- ${r.what.join(', ')} (${r.mine ? r.where : `${r.name}, ${r.where}`})`).join('\n')] : []),
  ]
  const go = t`Continue anyway`, ask = t`Ask them`
  const owner = session.user?.role === 'owner'
  if (a.ask.length) text.push(owner ? t`You can ask the other admins first: ${a.ask.join(', ')}.` : t`These admins have to agree: ${a.ask.join(', ')}.`)
  const b = await choose(text.join('\n\n'), titleOf(what), [...(a.ask.length ? [ask] : []), ...(!a.ask.length || owner ? [go] : []), t`Cancel`], 'warning')
  return b === go ? { force: owner } : b === ask ? await agreed(what) : null
}

/** Waits for the others. It ends when all have agreed, one has refused, or this user gives up. */
async function agreed(what: What): Promise<Consent | null> {
  live.asking = null
  send({ t: 'ask', what })
  const force = t`Continue anyway`, owner = session.user?.role === 'owner'
  const box = hold({ title: titleOf(what), message: t`Waiting for the other admins...`, icon: 'user', buttons: [...(owner ? [force] : []), t`Cancel`] })
  const every = setInterval(() => {
    const a = live.asking
    if (!live.on) return box.close('lost')
    if (!a) return
    if (a.ok) return box.close('ok')
    if (a.refused) return box.close('refused')
    const s = Math.max(0, Math.round((a.until - Date.now()) / 1000))
    box.say(t`Waiting for these admins to agree: ${a.waiting.join(', ')}.` + '\n\n' + t`Without an answer in ${s} seconds, it counts as no.`)
  }, 200)
  const b = await box.answer
  clearInterval(every)
  const a = live.asking as { id: string; refused: string } | null
  if (b === 'ok' && a) return { consent: a.id }
  send({ t: 'ask', what: '' })
  if (b === force) return { force: true }
  if (b === 'refused') {
    const again = await choose(t`${a?.refused} didn't agree.`, titleOf(what), [...(owner ? [force] : []), t`OK`], 'warning')
    if (again === force) return { force: true }
  }
  return null
}

/** Shows this admin what others ask for. Returns what closes it. */
export function beAsked(a: Asked): () => void {
  const text = a.what === 'update' ? t`${a.by} wants to update Stevedore95.` : a.what === 'reboot' ? t`${a.by} wants to restart the server.` : t`${a.by} wants to shut the server down.`
  const box = hold({
    title: titleOf(a.what as What), icon: 'question', buttons: [t`Allow`, t`Refuse`],
    message: text + '\n\n' + (a.what === 'update' ? t`You are cut off for a few seconds. Your windows and unsaved text come back; terminals start again.` : a.what === 'reboot' ? t`You are cut off until it runs again. Your windows and unsaved text come back; terminals start again.` : t`You are cut off until it is switched on again.`),
  })
  void box.answer.then((b) => b !== 'gone' && send({ t: 'answer', id: a.id, ok: b === t`Allow` }))
  return () => box.close('gone')
}
