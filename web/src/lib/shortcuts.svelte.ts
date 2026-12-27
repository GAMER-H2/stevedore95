// Keyboard shortcuts. Users can change them in Settings; only changes are stored.
import { dialogs, showError } from './dialogs.svelte'
import { isAdmin, session } from './session.svelte'
import { saveSettings, server } from './state.svelte'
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
  { title: 'Windows', actions: [
    { id: 'centre', label: 'Centre', key: A + 'KeyC', run: win(centre) },
    { id: 'maximise', label: 'Maximise', key: A + 'Enter', run: win((w) => !w.fixed && (w.max = !w.max)) },
    { id: 'restore', label: 'Back to previous size', key: A + 'KeyR', run: win(restore) },
    { id: 'left', label: 'Left half (tiled: move left)', key: A + 'ArrowLeft', run: win((w) => snap(w, 'left')) },
    { id: 'right', label: 'Right half (tiled: move right)', key: A + 'ArrowRight', run: win((w) => snap(w, 'right')) },
    { id: 'top', label: 'Top half (tiled: move up)', key: A + 'ArrowUp', run: win((w) => snap(w, 'up')) },
    { id: 'bottom', label: 'Bottom half (tiled: move down)', key: A + 'ArrowDown', run: win((w) => snap(w, 'down')) },
    { id: 'bigger', label: 'Bigger', key: A + 'Equal', run: win((w) => resizeBy(w, 1)), repeat: true },
    { id: 'smaller', label: 'Smaller', key: A + 'Minus', run: win((w) => resizeBy(w, -1)), repeat: true },
    { id: 'minimise', label: 'Minimise', key: A + 'KeyM', run: win(minimise) },
    { id: 'close', label: 'Close', key: A + 'KeyW', run: win(close) },
  ] },
  { title: 'Switching', actions: [
    { id: 'next', label: 'Next window', key: A + 'KeyN', run: () => cycle(1) },
    { id: 'previous', label: 'Previous window', key: A + 'KeyP', run: () => cycle(-1) },
    { id: 'focusLeft', label: 'Window to the left', key: A + 'KeyH', run: () => focusSide('left') },
    { id: 'focusDown', label: 'Window below', key: A + 'KeyJ', run: () => focusSide('down') },
    { id: 'focusUp', label: 'Window above', key: A + 'KeyK', run: () => focusSide('up') },
    { id: 'focusRight', label: 'Window to the right', key: A + 'KeyL', run: () => focusSide('right') },
    { id: 'desktop', label: 'Show desktop', key: A + 'KeyD', run: showDesktop },
  ] },
  { title: 'Auto tiling', actions: [
    { id: 'tiling', label: 'Turn tiling on or off', key: A + 'KeyY', run: () => setTilingPref(!server.settings?.tiling) },
    { id: 'float', label: 'Float or tile this window', key: A + 'KeyF', run: win(toggleFloat) },
    { id: 'flip', label: 'Side by side or stacked', key: A + 'KeyO', run: win(flipSplit) },
  ] },
  { title: 'Programs', actions: [
    { id: 'start', label: 'Start menu', key: A + 'KeyS', run: () => ((wm.start = !wm.start), (wm.search = null)) },
    { id: 'search', label: 'Search', key: A + 'Space', run: () => ((wm.search = wm.search === null ? '' : null), (wm.start = false)) },
    { id: 'files', label: 'My Computer', key: A + 'KeyE', run: () => open('explorer') },
    { id: 'terminal', label: 'Terminal', key: A + 'KeyX', run: () => open('terminal', { kind: 'host' }), admin: true },
    { id: 'tasks', label: 'Task Manager', key: A + 'KeyV', run: () => openOnce('tasks') },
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
  ArrowLeft: 'Left', ArrowRight: 'Right', ArrowUp: 'Up', ArrowDown: 'Down', Equal: '=', Minus: '-', Comma: ',', Period: '.', Slash: '/', Backslash: '\\',
  Semicolon: ';', Quote: "'", BracketLeft: '[', BracketRight: ']', Backquote: '`', Alt: mac ? 'Option' : 'Alt', Meta: mac ? 'Cmd' : 'Win',
}
export const pretty = (c: string) => c.split('+').map((k) => names[k] ?? k.replace(/^(Key|Digit)/, '')).join('+') || '(None)'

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
