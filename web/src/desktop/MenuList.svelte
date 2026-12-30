<script lang="ts">
  // One list of a menu, and the one that is open from it.
  import { d, scale } from '../lib/look/scale.svelte'
  import { menu, type MenuItem } from '../ui/menu.svelte'
  import MenuList from './MenuList.svelte'
  interface Props { items: MenuItem[]; place: (w: number, h: number) => { x: number; y: number }; /** Starts with the first item. */ focus?: boolean; back?: () => void }
  let { items, place, focus = false, back }: Props = $props()
  let el = $state<HTMLElement>()
  let pos = $state({ x: 0, y: 0 })
  let shown = $state(-1) // the item whose menu is open
  let keys = $state(false) // it was opened with the keyboard
  let timer: ReturnType<typeof setTimeout> | undefined
  $effect(() => {
    if (!el) return
    pos = place(el.offsetWidth, el.offsetHeight)
    if (focus) el.querySelector<HTMLElement>('button:not(:disabled)')?.focus()
    return () => clearTimeout(timer)
  })
  const buttons = () => [...el!.querySelectorAll<HTMLButtonElement>('button')]
  function show(n: number, byKey = false) {
    clearTimeout(timer)
    ;[shown, keys] = [n, byKey]
  }
  function pick(i: MenuItem, n: number, byKey: boolean) {
    if (i?.items) return show(n, byKey)
    menu.items = null
    i?.run?.()
  }
  /** The mouse opens and closes menus by resting on an item. */
  function over(e: PointerEvent, n: number) {
    if (e.pointerType === 'touch') return
    clearTimeout(timer)
    const to = items[n]?.items && !items[n].disabled ? n : -1
    if (to !== shown) timer = setTimeout(() => show(to), 250)
  }
  /** Beside its item, or on the other side if there is no room. On a phone it covers a part of this one. */
  function beside(n: number, w: number, h: number) {
    const r = el!.querySelector(`[data-n="${n}"]`)!.getBoundingClientRect(), box = el!.getBoundingClientRect(), z = scale.z, lap = d(3)
    const right = box.right / z - lap, left = box.left / z - w + lap
    return { x: right + w <= scale.w ? right : left >= 0 ? left : Math.max(0, scale.w - w), y: Math.max(0, Math.min(r.top / z - lap, scale.h - h)) }
  }
  function leave() {
    const n = shown
    show(-1)
    el!.querySelector<HTMLElement>(`[data-n="${n}"]`)?.focus()
  }
  function key(e: KeyboardEvent) {
    const all = buttons().filter((b) => !b.disabled), at = all.indexOf(document.activeElement as HTMLButtonElement)
    if (e.key === 'ArrowDown' || e.key === 'ArrowUp') all.at((at + (e.key === 'ArrowDown' ? 1 : at < 0 ? 0 : -1)) % all.length)?.focus()
    else if (e.key === 'ArrowRight' && items[+(all[at]?.dataset.n ?? -1)]?.items) show(+all[at]!.dataset.n!, true)
    else if (e.key === 'ArrowLeft' && back) back()
    else return
    e.preventDefault()
    e.stopPropagation()
  }
</script>

<div class="menu" bind:this={el} style:left="{pos.x}px" style:top="{pos.y}px" style:max-height="{scale.h}px" role="menu" tabindex="-1" onkeydown={key}>
  {#each items as item, n (n)}
    {#if item}
      <button role="menuitem" data-n={n} class={{ open: shown === n }} disabled={item.disabled} style:font-weight={item.bold ? 700 : 400} aria-haspopup={item.items ? 'menu' : undefined} aria-expanded={item.items ? shown === n : undefined}
        onpointerenter={(e) => over(e, n)} onclick={(e) => pick(item, n, !e.detail)}>{item.label}{#if item.items}<svg class="px" width="4" height="7"><path d="M0 0h1v1h1v1h1v1h1v1H3v1H2v1H1v1H0z" /></svg>{/if}</button>
    {:else}<hr />{/if}
  {/each}
</div>
{#if items[shown]?.items}{#key shown}<MenuList items={items[shown]!.items!} place={(w, h) => beside(shown, w, h)} focus={keys} back={leave} />{/key}{/if}

<style>
  .menu { overflow: auto; }
  button { position: relative; } button svg { position: absolute; right: 8px; top: calc(50% - 4px); fill: currentColor; }
</style>
