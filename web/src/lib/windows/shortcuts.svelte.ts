// Keyboard shortcuts. Users can change them in Settings; only changes are stored.
import { t } from '../i18n'
import { dialogs, showError } from '../dialogs.svelte'
import { isAdmin, session } from '../session.svelte'
import { saveSettings, server } from '../state.svelte'
import { centre, close, cycle, flipSplit, focusSide, minimise, open, openOnce, resizeBy, restore, showDesktop, snap, toggleFloat, wm, type Win } from './wm.svelte'

export interface Action {
  id: string
  label: string
  key: string
  run: () => unknown
  admin?: boolean
  repeat?: boolean
}

/** Runs on the active window, if there is one. */
const win = (fn: (w: Win) => unknown) => () => {
  const w = wm.windows.find((x) => x.id === wm.active && !x.min)
  if (w) return fn(w)
}
const A = 'Alt+Shift+'

export async function setTilingPref(on: boolean) {
  await saveSettings({ ...server.settings!, tiling: on }).catch(showError)
}

export const groups: { title: string; actions: Action[] }[] = [
  { title: t`Windows`, actions: [
    { id: 'centre', label: t`Centre`, key: A + 'KeyC', run: win(centre) },
    { id: 'maximise', label: t`Maximise`, key: A + 'Enter', run: win((w) => !w.fixed && (w.max = !w.max)) },
    { id: 'restore', label: t`Back to previous size`, key: A + 'KeyR', run: win(restore) },
    { id: 'left', label: t`Left half (tiled: move left)`, key: A + 'ArrowLeft', run: win((w) => snap(w, 'left')) },
    { id: 'right', label: t`Right half (tiled: move right)`, key: A + 'ArrowRight', run: win((w) => snap(w, 'right')) },
    { id: 'top', label: t`Top half (tiled: move up)`, key: A + 'ArrowUp', run: win((w) => snap(w, 'up')) },
    { id: 'bottom', label: t`Bottom half (tiled: move down)`, key: A + 'ArrowDown', run: win((w) => snap(w, 'down')) },
    { id: 'bigger', label: t`Bigger`, key: A + 'Equal', run: win((w) => resizeBy(w, 1)), repeat: true },
    { id: 'smaller', label: t`Smaller`, key: A + 'Minus', run: win((w) => resizeBy(w, -1)), repeat: true },
    { id: 'minimise', label: t`Minimise`, key: A + 'KeyM', run: win(minimise) },
    { id: 'close', label: t`Close`, key: A + 'KeyW', run: win(close) },
  ] },
  { title: t`Switching`, actions: [
    { id: 'next', label: t`Next window`, key: A + 'KeyN', run: () => cycle(1) },
    { id: 'previous', label: t`Previous window`, key: A + 'KeyP', run: () => cycle(-1) },
    { id: 'focusLeft', label: t`Window to the left`, key: A + 'KeyH', run: () => focusSide('left') },
    { id: 'focusDown', label: t`Window below`, key: A + 'KeyJ', run: () => focusSide('down') },
    { id: 'focusUp', label: t`Window above`, key: A + 'KeyK', run: () => focusSide('up') },
    { id: 'focusRight', label: t`Window to the right`, key: A + 'KeyL', run: () => focusSide('right') },
    { id: 'desktop', label: t`Show desktop`, key: A + 'KeyD', run: showDesktop },
  ] },
  { title: t`Auto tiling`, actions: [
    { id: 'tiling', label: t`Turn tiling on or off`, key: A + 'KeyY', run: () => setTilingPref(!server.settings?.tiling) },
    { id: 'float', label: t`Float or tile this window`, key: A + 'KeyF', run: win(toggleFloat) },
    { id: 'flip', label: t`Side by side or stacked`, key: A + 'KeyO', run: win(flipSplit) },
  ] },
  { title: t`Programs`, actions: [
    { id: 'start', label: t`Start menu`, key: A + 'KeyS', run: () => ((wm.start = !wm.start), (wm.search = null)) },
    { id: 'search', label: t`Search`, key: A + 'Space', run: () => ((wm.search = wm.search === null ? '' : null), (wm.start = false)) },
    { id: 'files', label: t`My Computer`, key: A + 'KeyE', run: () => open('explorer') },
    { id: 'terminal', label: t`Terminal`, key: A + 'KeyX', run: () => open('terminal', { kind: 'host' }), admin: true },
    { id: 'tasks', label: t`Task Manager`, key: A + 'KeyV', run: () => openOnce('tasks') },
  ] },
]

export const visible = (a: Action) => !a.admin || isAdmin()
export type Keys = Record<string, string>
/** The keys for an action; '' means it was turned off. */
export const keyOf = (a: Action, keys: Keys | undefined) => keys?.[a.id] ?? a.key

/** Turns a key press into text such as "Alt+Shift+KeyC". Physical keys, because Option on a Mac changes the letter. */
export function combo(e: KeyboardEvent): string {
  if (!e.code || /^(Alt|Shift|Control|Meta|OS|Caps|Fn)/.test(e.code)) return ''
  return [e.ctrlKey && 'Ctrl', e.altKey && 'Alt', e.shiftKey && 'Shift', e.metaKey && 'Meta', e.code].filter(Boolean).join('+')
}
/** Plain keys have to keep working for typing. */
export const usable = (c: string) => /^(Ctrl|Alt|Meta)\+/.test(c) || /^(Shift\+)?F\d+$/.test(c)

const mac = /Mac|iPhone|iPad/.test(navigator.platform)
const names: Record<string, string> = {
  ArrowLeft: t`Left`, ArrowRight: t`Right`, ArrowUp: t`Up`, ArrowDown: t`Down`, Equal: '=', Minus: '-', Comma: ',', Period: '.', Slash: '/', Backslash: '\\',
  Semicolon: ';', Quote: "'", BracketLeft: '[', BracketRight: ']', Backquote: '`', Ctrl: t`Ctrl`, Shift: t`Shift`, Space: t`Space`, Alt: mac ? 'Option' : 'Alt', Meta: mac ? 'Cmd' : 'Win',
}
export const pretty = (c: string) => c.split('+').map((k) => names[k] ?? k.replace(/^(Key|Digit)/, '')).join('+') || t`(None)`

/** Set while Settings waits for a new key, so the old one doesn't fire. */
export const recording = $state({ on: false })

export function onKey(e: KeyboardEvent) {
  if (recording.on || dialogs.list.length || session.leaving) return
  const c = combo(e)
  if (!c || !usable(c)) return
  const action = groups.flatMap((g) => g.actions).find((a) => visible(a) && keyOf(a, server.settings?.keys) === c)
  if (!action) return
  e.preventDefault()
  e.stopPropagation()
  if (!e.repeat || action.repeat) action.run()
}
