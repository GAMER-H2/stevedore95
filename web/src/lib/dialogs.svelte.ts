import { t } from './i18n'
import type { IconName } from '../ui/icons'
import { play, type SoundEvent } from './sounds.svelte'

export interface Dialog {
  id: number
  title: string
  message: string
  icon: IconName
  buttons: string[]
  input?: { value: string; password?: boolean }
  check?: { label: string; value: boolean }
  resolve: (button: string | null) => void
}

export const dialogs = $state({ list: [] as Dialog[] })
let nextId = 1
const sounds: Partial<Record<IconName, SoundEvent>> = { info: 'info', error: 'error', warning: 'warning', question: 'question', shutdown: 'question' }

type Given = Omit<Dialog, 'id' | 'resolve'>
function show(d: Given, id = nextId++): Promise<{ button: string | null; value: string; checked: boolean }> {
  const sound = !d.input && sounds[d.icon]
  if (sound) play(sound)
  return new Promise((done) => {
    dialogs.list.push({
      ...d, id,
      resolve(button) {
        const i = dialogs.list.findIndex((x) => x.id === id)
        if (i < 0) return
        const [gone] = dialogs.list.splice(i, 1)
        done({ button, value: gone!.input?.value ?? '', checked: gone!.check?.value ?? false })
      },
    })
  })
}

/** A dialog whose text changes, and that can be closed from here. */
export function hold(d: Given) {
  const id = nextId++, find = () => dialogs.list.find((x) => x.id === id)
  const answer = show(d, id).then((r) => r.button)
  return { answer, say: (message: string) => void (find() && (find()!.message = message)), close: (button: string) => find()?.resolve(button) }
}

export const alert = (message: string, title = 'Stevedore95', icon: IconName = 'info') =>
  show({ title, message, icon, buttons: [t`OK`] }).then(() => {})

export const showError = (e: unknown, title = t`Error`) => alert((e instanceof Error ? e.message : String(e)).replace(/^./, (c) => c.toUpperCase()), title, 'error')

export const confirm = (message: string, title: string, ok = t`Yes`, icon: IconName = 'question') =>
  show({ title, message, icon, buttons: [ok, ok === t`Yes` ? t`No` : t`Cancel`] }).then((r) => r.button === ok)

export const choose = (message: string, title: string, buttons: string[], icon: IconName = 'question') =>
  show({ title, message, icon, buttons }).then((r) => r.button)

export const confirmCheck = (message: string, title: string, ok: string, check: string, icon: IconName = 'warning') =>
  show({ title, message, icon, buttons: [ok, t`Cancel`], check: { label: check, value: false } }).then((r) => ({ ok: r.button === ok, checked: r.checked }))

export const password = (message: string, title: string) =>
  show({ title, message, icon: 'question', buttons: [t`OK`, t`Cancel`], input: { value: '', password: true } }).then((r) => (r.button === t`OK` ? r.value : null))

export const prompt = (message: string, title: string, value = '') =>
  show({ title, message, icon: 'question', buttons: [t`OK`, t`Cancel`], input: { value } }).then((r) => (r.button === t`OK` ? r.value : null))
