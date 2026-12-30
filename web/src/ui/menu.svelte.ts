import { scale } from '../lib/look/scale.svelte'
import { claim } from '../lib/touch'

/** Something to choose, a menu of its own (items), or null for a line between them. */
export type MenuItem = { label: string; run?: () => unknown; items?: MenuItem[]; disabled?: boolean; bold?: boolean } | null
export const menu = $state({ items: null as MenuItem[] | null, x: 0, y: 0 })

export function showMenu(e: { clientX: number; clientY: number; preventDefault(): void; stopPropagation(): void }, items: MenuItem[]) {
  e.preventDefault()
  e.stopPropagation()
  claim()
  Object.assign(menu, { items, x: e.clientX / scale.z, y: e.clientY / scale.z })
}

/** A menu in a menu. It isn't there without anything in it. */
export const submenu = (label: string, items: MenuItem[]): MenuItem[] => (items.length ? [{ label, items, disabled: items.every((i) => !i || i.disabled) }] : [])
