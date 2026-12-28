<script lang="ts">
  import { t } from '../lib/i18n'
  import { tick, untrack, type Component } from 'svelte'
  import { d, scale } from '../lib/look/scale.svelte'
  import { aim, fly, grow, leave, moves, played, taskRect } from '../lib/look/motion'
  import { server } from '../lib/state.svelte'
  import { theme } from '../lib/look/theme.svelte'
  import { layout, moveEdge, type Rect } from '../lib/windows/tiling'
  import { close, dock, focus, fresh, minimise, reframe, swapTiles, tileOf, wm, type Win } from '../lib/windows/wm.svelte'
  import AppIcon from '../ui/AppIcon.svelte'
  import Icon from '../ui/Icon.svelte'

  let { win, content: Content }: { win: Win; content: Component<any> } = $props()
  const active = $derived(wm.active === win.id)

  const tile = $derived(tileOf(win))
  let box = $state<HTMLElement>()
  let inner = $state<HTMLElement>()
  let title = $state<HTMLElement>()

  // --- appearing, moving away and changing size
  /** What it is doing, as a class for the styles. */
  let phase = $state('')
  /** Not shown. This follows win.min when the animation is over. */
  // svelte-ignore state_referenced_locally
  let away = $state(win.min)
  // svelte-ignore state_referenced_locally
  let wasMin = win.min, wasMax = win.max, turn = 0, dragging = false
  async function act(name: string) {
    const mine = ++turn
    phase = name
    await played(box!)
    if (mine !== turn) return false
    phase = ''
    return true
  }
  /** The title bar flies to its new place, and then the rest is there. */
  async function flight(from: DOMRect | undefined) {
    const mine = ++turn
    phase = 'flying'
    await tick()
    if (from && title) await fly(title, from, title.getBoundingClientRect())
    if (mine === turn) phase = ''
  }
  async function hide() {
    const from = title!.getBoundingClientRect()
    aim(box!, win.id)
    if (!(await act('minimising')) || !win.min) return
    away = true
    const to = moves() !== '7' && taskRect(win.id)
    if (to) fly(title!, from, to)
  }
  async function show() {
    away = false
    if (moves() !== '7') await flight(taskRect(win.id))
    await tick()
    if (win.min || !box) return
    aim(box, win.id)
    act('restoring')
  }
  $effect(() => {
    if (fresh.delete(win.id)) untrack(() => act('opening'))
  })
  $effect(() => {
    if (win.min === wasMin) return
    wasMin = win.min
    untrack(() => (win.min ? hide() : show()))
  })
  $effect.pre(() => {
    if (win.max === wasMax) return
    wasMax = win.max
    if (!box || !title || away || dragging) return
    const from = box.getBoundingClientRect(), bar = title.getBoundingClientRect()
    if (moves() === '7') tick().then(() => box && grow(box, from))
    else untrack(() => flight(bar))
  })

  // A theme can have a wider frame or a higher title. The contents keep their room.
  $effect(() => {
    void [theme.stamp, scale.k, scale.touch]
    if (win.max || away || !box || !inner) return
    reframe(box.offsetWidth - inner.offsetWidth, box.offsetHeight - inner.offsetHeight)
  })
  /** While the keyboard of a tablet is open, a window moves into the part that is left. */
  const rect = $derived.by(() => {
    const r = tile ?? win, h = Math.min(r.h, wm.area.h)
    return scale.typing ? { x: r.x, y: Math.max(0, Math.min(r.y, wm.area.h - h)), w: r.w, h } : r
  })
  const whole = Math.round // so that the contents stay sharp
  const outline = $derived(server.settings?.windowDrag === 'frame' || (server.settings?.windowDrag !== 'full' && moves() === '95'))
  /** How far a tile is being dragged from its place, with "show contents" on. */
  let shift = $state<[number, number] | null>(null)

  /** move runs while dragging; done runs once, with false if it was cancelled with Escape. */
  function track(e: PointerEvent, move: (dx: number, dy: number, m: PointerEvent) => void, done: (ok: boolean) => void) {
    if (e.button !== 0) return
    const el = e.currentTarget as HTMLElement
    const { clientX: sx, clientY: sy } = e
    let moved = false
    el.setPointerCapture(e.pointerId)
    const onMove = (m: PointerEvent) => {
      const dx = (m.clientX - sx) / scale.z, dy = (m.clientY - sy) / scale.z
      if (!moved && Math.hypot(dx, dy) < 3) return // just a click
      moved = true
      move(dx, dy, m)
    }
    const finish = (ok: boolean) => {
      el.removeEventListener('pointermove', onMove)
      el.removeEventListener('pointerup', up)
      el.removeEventListener('pointercancel', cancel)
      window.removeEventListener('keydown', key, true)
      wm.ghost = null
      if (moved) done(ok)
    }
    const up = () => finish(true)
    const cancel = () => finish(false)
    const key = (k: KeyboardEvent) => {
      if (k.key !== 'Escape') return
      k.preventDefault()
      k.stopPropagation()
      cancel()
    }
    el.addEventListener('pointermove', onMove)
    el.addEventListener('pointerup', up)
    el.addEventListener('pointercancel', cancel)
    window.addEventListener('keydown', key, true)
  }

  function drag(e: PointerEvent) {
    /** As in Windows 7: the edges of the screen take windows, and dragging gives them their size back. */
    const snaps = moves() === '7' && !win.fixed && wm.area.w >= d(700)
    if ((win.max && !snaps) || (e.target as HTMLElement).closest('button')) return
    if (tile && !win.max) return dragTile(e, tile)
    const was = { x: win.x, y: win.y, w: win.w, h: win.h, max: win.max, before: win.before }
    let from: Rect = { x: win.x, y: win.y, w: win.w, h: win.h }
    const old = !snaps ? undefined : win.max ? from : win.before
    const px = e.clientX / scale.z, shown = win.max ? wm.area : from
    if (old) from = { ...old, x: px - old.w * Math.min(1, Math.max(0, (px - shown.x) / shown.w)), y: shown.y }
    let to = from
    track(e, (dx, dy, m) => {
      if (old && !dragging) {
        dragging = true
        Object.assign(win, from, { max: false, before: undefined })
      }
      dragging = true
      // Always leave some of the title bar where it can be grabbed again.
      to = { ...from, x: Math.max(60 - from.w, Math.min(wm.area.w - 60, from.x + dx)), y: Math.max(0, Math.min(wm.area.h - 20, from.y + dy)) }
      if (snaps) {
        const { w, h } = wm.area, x = m.clientX, half = Math.floor(w / 2)
        wm.snap = m.clientY <= 1 ? { ...wm.area } : x <= 1 ? { x: 0, y: 0, w: half, h } : x >= innerWidth - 2 ? { x: w - half, y: 0, w: half, h } : null
      }
      if (outline) wm.ghost = to
      else Object.assign(win, to)
    }, (ok) => {
      const at = wm.snap
      wm.snap = null
      if (!ok) Object.assign(win, was)
      else {
        Object.assign(win, to, { before: undefined })
        if (at) {
          const now = box!.getBoundingClientRect()
          dock(win, at, { ...to, y: Math.max(to.y, d(20)) })
          tick().then(() => box && grow(box, now))
        }
      }
      tick().then(() => (dragging = false))
    })
  }

  /** A tile trades places with the one it is dropped on. */
  function dragTile(e: PointerEvent, from: Rect) {
    let over: Win | undefined
    track(e, (dx, dy, m) => {
      over = wm.windows.find((w) => {
        const r = w.id !== win.id && !w.min && tileOf(w)
        const x = m.clientX / scale.z, y = m.clientY / scale.z
        return r && x >= r.x && x < r.x + r.w && y >= r.y && y < r.y + r.h
      })
      if (!outline) shift = [dx, dy]
      wm.ghost = over ? tileOf(over)! : outline ? { ...from, x: from.x + dx, y: from.y + dy } : null
    }, (ok) => {
      shift = null
      if (ok && over) swapTiles(win.id, over.id)
    })
  }

  function resize(e: PointerEvent, dir: string) {
    if (tile) return resizeTile(e, dir)
    const from: Rect = { x: win.x, y: win.y, w: win.w, h: win.h }
    let to = from
    track(e, (dx, dy) => {
      to = { ...from }
      if (dir.includes('e')) to.w = Math.max(d(240), from.w + dx)
      if (dir.includes('s')) to.h = Math.max(d(140), from.h + dy)
      if (dir.includes('w')) {
        to.w = Math.max(d(240), from.w - dx)
        to.x = from.x + from.w - to.w
      }
      if (dir.includes('n')) {
        to.h = Math.max(d(140), Math.min(from.y + from.h, from.h - dy))
        to.y = from.y + from.h - to.h
      }
      if (outline) wm.ghost = to
      else Object.assign(win, to)
    }, (ok) => {
      Object.assign(win, ok ? to : from)
      if (ok) win.before = undefined
    })
  }

  /** Moves the split next to the edge, so the neighbours give way. */
  function resizeTile(e: PointerEvent, dir: string) {
    const from = wm.tree!
    let to = from
    track(e, (dx, dy) => {
      to = from
      for (const [c, side, px] of [['e', 'right', dx], ['w', 'left', dx], ['s', 'down', dy], ['n', 'up', dy]] as const)
        if (dir.includes(c)) to = moveEdge(to, win.id, side, px, wm.area)
      if (outline) wm.ghost = layout(to, wm.area).get(win.id) ?? null
      else wm.tree = to
    }, (ok) => (wm.tree = ok ? to : from))
  }
</script>

<div
  bind:this={box} out:leave|global={{ id: win.id }} class={['window', phase, { max: win.max, active, fixed: win.fixed }]} data-win={win.id} role="dialog" aria-label={win.title} tabindex="-1"
  style:display={away ? 'none' : 'flex'} style:z-index={shift ? 3e6 : tile && !win.max ? win.z : win.z + 1e6}
  style:translate={shift ? `${shift[0]}px ${shift[1]}px` : null}
  style:left="{whole(rect.x)}px" style:top="{whole(rect.y)}px" style:width="{whole(rect.w)}px" style:height="{whole(rect.h)}px"
  onpointerdowncapture={() => !active && focus(win)}
>
  <!-- svelte-ignore a11y_no_static_element_interactions -->
  <div bind:this={title} class={['title', { active }]} onpointerdown={drag} ondblclick={(e) => !win.fixed && !(e.target as HTMLElement).closest('button') && (win.max = !win.max)}>
    {#if win.image}<AppIcon src={win.image} size={16} />{:else}<Icon name={win.icon} />{/if}
    <span>{win.title}</span>
    <button class="min" aria-label={t`Minimise`} onclick={() => minimise(win)}><svg class="px" width="6" height="7"><path d="M0 5h6v2H0z" /></svg></button>
    {#if !win.fixed}
      <button class={win.max ? 'restore' : 'big'} aria-label={win.max ? t`Restore` : t`Maximise`} onclick={() => (win.max = !win.max)}>
        {#if win.max}
          <svg class="px" width="8" height="9"><path fill-rule="evenodd" d="M2 0h6v6H6v3H0V3h2zM3 2v1h3v2h1V2zM1 5v3h4V5z" /></svg>
        {:else}
          <svg class="px" width="9" height="9"><path fill-rule="evenodd" d="M0 0h9v9H0zM1 2v6h7V2z" /></svg>
        {/if}
      </button>
    {/if}
    <button class="x" aria-label={t`Close`} onclick={() => close(win)}><svg class="px" width="8" height="7"><path d="M0 0h2v1h1v1h2V1h1V0h2v1H7v1H6v1H5v1h1v1h1v1h1v1H6V6H5V5H3v1H2v1H0V6h1V5h1V4h1V3H2V2H1V1H0z" /></svg></button>
  </div>
  <div class="content" bind:this={inner}><Content {win} {...win.props} /></div>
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
  .title.active { background: var(--title); color: var(--title-text); }
  .title span { flex: 1; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .title button { min-width: 0; min-height: 0; width: 16px; height: 14px; padding: 0; }
  .title button:active { padding: 1px 0 0 1px; }
  .title .x { margin-left: 2px; }
  .title :global(svg) { shape-rendering: crispEdges; } .title button svg { zoom: var(--sign); }
  .content { flex: 1; min-height: 0; display: flex; flex-direction: column; margin-top: 1px; }
  .grip { position: absolute; touch-action: none; }
  .n { top: -2px; left: 8px; right: 8px; height: 5px; cursor: ns-resize; }
  .s { bottom: -2px; left: 8px; right: 8px; height: 5px; cursor: ns-resize; }
  .e { right: -2px; top: 8px; bottom: 8px; width: 5px; cursor: ew-resize; }
  .w { left: -2px; top: 8px; bottom: 8px; width: 5px; cursor: ew-resize; }
  .ne { top: -2px; right: -2px; } .nw { top: -2px; left: -2px; } .se { bottom: -2px; right: -2px; } .sw { bottom: -2px; left: -2px; }
  .ne, .nw, .se, .sw { width: 12px; height: 12px; }
  :global(.touch) .grip:is(.n, .s) { height: 14px; } :global(.touch) .grip:is(.e, .w) { width: 14px; } :global(.touch) .grip:is(.ne, .nw, .se, .sw) { width: 24px; height: 24px; }
  :global(.touch) .grip:is(.n, .ne, .nw) { top: -10px; } :global(.touch) .grip:is(.s, .se, .sw) { bottom: -10px; } :global(.touch) .grip:is(.w, .nw, .sw) { left: -10px; } :global(.touch) .grip:is(.e, .ne, .se) { right: -10px; }
  .ne, .sw { cursor: nesw-resize; } .nw, .se { cursor: nwse-resize; }
</style>
