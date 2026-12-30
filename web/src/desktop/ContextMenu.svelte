<script lang="ts">
  import { scale } from '../lib/look/scale.svelte'
  import { claim } from '../lib/touch'
  import { menu } from '../ui/menu.svelte'
  import MenuList from './MenuList.svelte'
  let el = $state<HTMLElement>()
  /** With a finger, that only closes the menu, and doesn't open what is there. */
  function outside(e: PointerEvent) {
    if (!menu.items || el?.contains(e.target as Node)) return
    menu.items = null
    if (claim()) e.stopPropagation()
  }
  const place = (w: number, h: number) => ({ x: Math.max(0, Math.min(menu.x, scale.w - w)), y: Math.max(0, menu.y + h > scale.h ? Math.min(menu.y, scale.h) - h : menu.y) })
</script>

<svelte:window onkeydown={(e) => e.key === 'Escape' && (menu.items = null)} onblur={() => (menu.items = null)} onpointerdowncapture={outside} />

{#if menu.items}<div bind:this={el} class="menus">{#key menu.items}<MenuList items={menu.items} {place} focus />{/key}</div>{/if}

<style>.menus { display: contents; }</style>
