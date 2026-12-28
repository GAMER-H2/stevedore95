import { scale } from '../lib/look/scale.svelte'

export type MenuItem = { label: string; run: () => unknown; disabled?: boolean; bold?: boolean } | null // null is a separator
export const menu = $state({ items: null as MenuItem[] | null, x: 0, y: 0 })

export function showMenu(e: { clientX: number; clientY: number; preventDefault(): void; stopPropagation(): void }, items: MenuItem[]) {
  e.preventDefault()
  e.stopPropagation()
  Object.assign(menu, { items, x: e.clientX / scale.z, y: e.clientY / scale.z })
}
