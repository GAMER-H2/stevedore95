<script lang="ts">
  import type { Component } from 'svelte'
  import { TASKBAR, close, focus, minimise, wm, type Win } from '../lib/wm.svelte'
  import Icon from './Icon.svelte'

  let { win, content: Content }: { win: Win; content: Component<any> } = $props()
  const active = $derived(wm.active === win.id)

  function track(e: PointerEvent, move: (dx: number, dy: number) => void) {
    if (e.button !== 0) return
    const el = e.currentTarget as HTMLElement
    const { clientX: sx, clientY: sy } = e
    el.setPointerCapture(e.pointerId)
    const onMove = (m: PointerEvent) => move(m.clientX - sx, m.clientY - sy)
    const done = () => {
      el.removeEventListener('pointermove', onMove)
      el.removeEventListener('pointerup', done)
      el.removeEventListener('pointercancel', done)
    }
    el.addEventListener('pointermove', onMove)
    el.addEventListener('pointerup', done)
    el.addEventListener('pointercancel', done)
  }

  function drag(e: PointerEvent) {
    if (win.max || (e.target as HTMLElement).closest('button')) return
    const { x, y } = win
    track(e, (dx, dy) => {
      // Always leave some of the title bar where it can be grabbed again.
      win.x = Math.max(60 - win.w, Math.min(innerWidth - 60, x + dx))
      win.y = Math.max(0, Math.min(innerHeight - TASKBAR - 20, y + dy))
    })
  }

  function resize(e: PointerEvent, dir: string) {
    const { x, y, w, h } = win
    track(e, (dx, dy) => {
      if (dir.includes('e')) win.w = Math.max(240, w + dx)
      if (dir.includes('s')) win.h = Math.max(140, h + dy)
      if (dir.includes('w')) {
        win.w = Math.max(240, w - dx)
        win.x = x + w - win.w
      }
      if (dir.includes('n')) {
        win.h = Math.max(140, Math.min(y + h, h - dy))
        win.y = y + h - win.h
      }
    })
  }
</script>

<div
  class={['window', { max: win.max }]} role="dialog" aria-label={win.title} tabindex="-1"
  style:display={win.min ? 'none' : 'flex'} style:z-index={win.z}
  style:left="{win.x}px" style:top="{win.y}px" style:width="{win.w}px" style:height="{win.h}px"
  onpointerdowncapture={() => !active && focus(win)}
>
  <!-- svelte-ignore a11y_no_static_element_interactions -->
  <div class={['title', { active }]} onpointerdown={drag} ondblclick={(e) => !win.fixed && !(e.target as HTMLElement).closest('button') && (win.max = !win.max)}>
    <Icon name={win.icon} />
    <span>{win.title}</span>
    <button aria-label="Minimise" onclick={() => minimise(win)}><svg width="6" height="7"><path d="M0 5h6v2H0z" /></svg></button>
    {#if !win.fixed}
      <button aria-label={win.max ? 'Restore' : 'Maximise'} onclick={() => (win.max = !win.max)}>
        {#if win.max}
          <svg width="8" height="9"><path fill-rule="evenodd" d="M2 0h6v6H6v3H0V3h2zM3 2v1h3v2h1V2zM1 5v3h4V5z" /></svg>
        {:else}
          <svg width="9" height="9"><path fill-rule="evenodd" d="M0 0h9v9H0zM1 2v6h7V2z" /></svg>
        {/if}
      </button>
    {/if}
    <button class="x" aria-label="Close" onclick={() => close(win)}><svg width="8" height="7"><path d="M0 0h2v1h1v1h2V1h1V0h2v1H7v1H6v1H5v1h1v1h1v1h1v1H6V6H5V5H3v1H2v1H0V6h1V5h1V4h1V3H2V2H1V1H0z" /></svg></button>
  </div>
  <div class="content"><Content {win} {...win.props} /></div>
  {#if !win.fixed && !win.max}
    {#each ['n', 's', 'e', 'w', 'ne', 'nw', 'se', 'sw'] as dir (dir)}
      <!-- svelte-ignore a11y_no_static_element_interactions -->
      <div class="grip {dir}" onpointerdown={(e) => resize(e, dir)}></div>
    {/each}
  {/if}
</div>

<style>
  .window { position: absolute; flex-direction: column; padding: 3px; background: var(--face); box-shadow: var(--window); outline: 0; }
  .window.max { left: 0 !important; top: 0 !important; width: 100% !important; height: 100% !important; }
  .title { display: flex; align-items: center; gap: 3px; height: 18px; padding: 0 2px; flex: none; background: var(--shadow); color: var(--face); font-weight: 700; touch-action: none; }
  .title.active { background: var(--title); color: #fff; }
  .title span { flex: 1; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .title button { min-width: 0; min-height: 0; width: 16px; height: 14px; padding: 0; }
  .title button:active { padding: 1px 0 0 1px; }
  .title .x { margin-left: 2px; }
  .title :global(svg) { shape-rendering: crispEdges; }
  .content { flex: 1; min-height: 0; display: flex; flex-direction: column; margin-top: 1px; }
  .grip { position: absolute; touch-action: none; }
  .n { top: -2px; left: 8px; right: 8px; height: 5px; cursor: ns-resize; }
  .s { bottom: -2px; left: 8px; right: 8px; height: 5px; cursor: ns-resize; }
  .e { right: -2px; top: 8px; bottom: 8px; width: 5px; cursor: ew-resize; }
  .w { left: -2px; top: 8px; bottom: 8px; width: 5px; cursor: ew-resize; }
  .ne { top: -2px; right: -2px; } .nw { top: -2px; left: -2px; } .se { bottom: -2px; right: -2px; } .sw { bottom: -2px; left: -2px; }
  .ne, .nw, .se, .sw { width: 12px; height: 12px; }
  .ne, .sw { cursor: nesw-resize; } .nw, .se { cursor: nwse-resize; }
</style>
