<script lang="ts">
  import { menu, type MenuItem } from './menu.svelte'
  let el = $state<HTMLElement>()
  let pos = $state({ x: 0, y: 0 })
  $effect(() => {
    if (!menu.items || !el) return
    pos = { x: Math.max(0, Math.min(menu.x, innerWidth - el.offsetWidth)), y: Math.max(0, menu.y + el.offsetHeight > innerHeight ? Math.min(menu.y, innerHeight) - el.offsetHeight : menu.y) }
    el.querySelector('button')?.focus()
  })
  function pick(i: MenuItem) {
    menu.items = null
    i?.run()
  }
  function key(e: KeyboardEvent) {
    if (!menu.items) return
    if (e.key === 'Escape') menu.items = null
    if (e.key !== 'ArrowDown' && e.key !== 'ArrowUp') return
    e.preventDefault()
    const all = [...el!.querySelectorAll<HTMLButtonElement>('button:not(:disabled)')]
    const at = all.indexOf(document.activeElement as HTMLButtonElement)
    all.at((at + (e.key === 'ArrowDown' ? 1 : -1)) % all.length)?.focus()
  }
</script>

<svelte:window onkeydown={key} onblur={() => (menu.items = null)} onpointerdowncapture={(e) => menu.items && !el?.contains(e.target as Node) && (menu.items = null)} />

{#if menu.items}
  <div class="menu" bind:this={el} style:left="{pos.x}px" style:top="{pos.y}px" role="menu">
    {#each menu.items as item, n (n)}
      {#if item}<button role="menuitem" disabled={item.disabled} style:font-weight={item.bold ? 700 : 400} onclick={() => pick(item)}>{item.label}</button>{:else}<hr />{/if}
    {/each}
  </div>
{/if}
