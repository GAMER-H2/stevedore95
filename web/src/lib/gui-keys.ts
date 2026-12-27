// Turns keys of the browser into the numbers that X11 has for them.
const named: Record<string, number> = {
  Backspace: 0xff08, Tab: 0xff09, Enter: 0xff0d, Escape: 0xff1b, Delete: 0xffff, Home: 0xff50, ArrowLeft: 0xff51, ArrowUp: 0xff52, ArrowRight: 0xff53, ArrowDown: 0xff54,
  PageUp: 0xff55, PageDown: 0xff56, End: 0xff57, Insert: 0xff63, ContextMenu: 0xff67, Pause: 0xff13, PrintScreen: 0xff61, ScrollLock: 0xff14, Help: 0xff6a, Clear: 0xff0b,
}
const right: Record<string, number> = { Shift: 0xffe1, Control: 0xffe3, Alt: 0xffe9 }

export interface Key { key: string; code: string; ctrlKey: boolean; altKey: boolean; metaKey: boolean; location?: number }

/** 0 is a key that programs don't get. */
export function symbol(e: Key, mac = false): number {
  if (e.key in right) return mac && e.key === 'Alt' ? 0 : right[e.key]! + (e.location === 2 ? 1 : 0) // on a Mac, Option makes characters
  if (e.key === 'Meta') return mac ? 0xffe3 : 0 // Command does what Ctrl does here
  if (e.key in named) return named[e.key]!
  const f = /^F(\d+)$/.exec(e.key)
  if (f && +f[1]! <= 24) return 0xffbd + +f[1]!
  const letters = [...e.key]
  if (letters.length !== 1) return 0
  // Shortcuts are Latin letters for programs, whatever the keyboard has.
  const physical = /^(?:Key([A-Z])|Digit(\d))$/.exec(e.code)
  if ((e.ctrlKey || e.altKey || e.metaKey) && physical && e.key.codePointAt(0)! > 127 && !mac) return (physical[1]?.toLowerCase() ?? physical[2]!).charCodeAt(0)
  return ofCharacter(letters[0]!)
}
export function ofCharacter(c: string): number {
  const n = c.codePointAt(0)!
  return n < 32 || (n >= 127 && n < 160) ? 0 : n < 256 ? n : 0x1000000 + n
}

/** The names of mouse pointers in X11, as far as they differ from those on the web. */
const pointers: Record<string, string> = {
  left_ptr: 'default', arrow: 'default', top_left_arrow: 'default', xterm: 'text', ibeam: 'text', hand: 'pointer', hand1: 'pointer', hand2: 'pointer', pointing_hand: 'pointer', watch: 'wait', left_ptr_watch: 'progress', half_busy: 'progress',
  cross: 'crosshair', tcross: 'crosshair', fleur: 'move', size_all: 'move', openhand: 'grab', closedhand: 'grabbing', forbidden: 'not-allowed', crossed_circle: 'not-allowed', question_arrow: 'help', whats_this: 'help',
  sb_h_double_arrow: 'ew-resize', sb_v_double_arrow: 'ns-resize', h_double_arrow: 'ew-resize', v_double_arrow: 'ns-resize', size_hor: 'ew-resize', size_ver: 'ns-resize', size_fdiag: 'nwse-resize', size_bdiag: 'nesw-resize', split_h: 'col-resize', split_v: 'row-resize',
  left_side: 'w-resize', right_side: 'e-resize', top_side: 'n-resize', bottom_side: 's-resize', top_left_corner: 'nw-resize', top_right_corner: 'ne-resize', bottom_left_corner: 'sw-resize', bottom_right_corner: 'se-resize',
}
export const pointerName = (x: string) => pointers[x] ?? x
