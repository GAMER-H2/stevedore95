<script lang="ts">
  // A window of a graphical program on the server. The keyboard and mouse go there.
  import { untrack } from 'svelte'
  import { canvasOf, give, gui, mag, measure, place, send, tellScreen } from '../../lib/viewer/viewer.svelte'
  import { symbol } from '../../lib/viewer/keys'
  import { scale } from '../../lib/look/scale.svelte'
  import { claim } from '../../lib/touch'
  import { rectOf, wm, type Win } from '../../lib/windows/wm.svelte'
  import Keys from '../../ui/Keys.svelte'
  let { win, id }: { win: Win; id: number } = $props()
  const mac = /Mac|iPhone|iPad/.test(navigator.platform)
  const view = $derived(gui.views[id])
  const popups = $derived(Object.entries(gui.views).filter(([, v]) => v.popup === id).map(([i, v]) => ({ id: +i, v })))
  const active = $derived(wm.active === win.id && !win.min)
  /** The keys that a phone doesn't have. Smaller windows have the size that their program wants. */
  const more = $derived(scale.touch && win.max)
  let extra = $state<ReturnType<typeof Keys>>()
  let keys: HTMLTextAreaElement
  let box: HTMLElement

  const show = (id: number) => (el: HTMLElement) => {
    const c = canvasOf(id)
    mag()
    measure(c)
    el.append(c)
    return () => c.remove()
  }

  // --- the window
  let wait: ReturnType<typeof setTimeout> | undefined
  let first = true
  $effect(() => {
    const r = rectOf(win)
    void [r.x, r.y, r.w, r.h, win.max, mag(), scale.typing, more]
    clearTimeout(wait)
    // Programs draw everything again for each size.
    if (first) untrack(() => place(id, win, box))
    else wait = setTimeout(() => place(id, win, box), 80)
    first = false
    return () => clearTimeout(wait)
  })
  $effect(() => {
    void [wm.area.w, wm.area.h, mag()]
    untrack(tellScreen)
  })
  $effect(() => {
    if (!active) return
    send('focus', { ID: id })
    keys.focus({ preventScroll: true })
    return () => (release(), send('blur'))
  })
  $effect(() => {
    if (!win.min) return
    send('hide', { ID: id, On: true })
    return () => send('hide', { ID: id })
  })
  $effect(() => {
    win.beforeClose = () => (send('close', { ID: id }), false) // it closes when the program does it
    win.nav = (back) => {
      send('button', { ID: id, ...last, B: back ? 8 : 9, On: true })
      send('button', { ID: id, ...last, B: back ? 8 : 9 })
    }
  })

  // --- the mouse
  let last = { X: 0, Y: 0 }
  let pressed = 0
  let queued = 0
  function where(e: { clientX: number; clientY: number }, of: number) {
    const c = canvasOf(of), r = c.getBoundingClientRect(), z = r.width / c.width || 1
    return (last = { X: Math.floor((e.clientX - r.left) / z), Y: Math.floor((e.clientY - r.top) / z) })
  }
  const BUTTONS = [[1, 1], [2, 3], [4, 2]] as const // what the browser and X11 call them
  /** A finger that may still become a right click: the button isn't down until it moves or lets go. */
  let resting: { x: number; y: number } | null = null
  const click = (of: number, at: typeof last, B: number, On: boolean) => send('button', { ID: of, ...at, B, On })
  function finger(e: PointerEvent, of: number) {
    if (e.type === 'pointerdown') return void ((resting = { x: e.clientX, y: e.clientY }), send('move', { ID: of, ...where(e, of) }))
    if (!resting) return mouse(e, of)
    if (e.type === 'pointermove' && Math.hypot(e.clientX - resting.x, e.clientY - resting.y) < 10) return
    const at = where({ clientX: resting.x, clientY: resting.y }, of)
    resting = null
    if (e.type === 'pointercancel') return
    click(of, at, 1, true)
    pressed = 1
    mouse(e, of)
  }
  function hold(e: MouseEvent, of: number) {
    if (!claim()) return
    const at = where(e, of)
    click(of, at, 3, true)
    click(of, at, 3, false)
  }
  const pointer = (e: PointerEvent, of: number) => (e.pointerType === 'touch' ? e.isPrimary && finger(e, of) : mouse(e, of))
  function mouse(e: PointerEvent, of: number) {
    const now = e.type === 'pointercancel' ? 0 : e.buttons & 7
    const at = where(e, of)
    if (now === pressed) {
      // Not more often than the screen shows it.
      queued ||= requestAnimationFrame(() => ((queued = 0), send('move', { ID: of, ...last })))
      return
    }
    for (const [bit, B] of BUTTONS) if ((now ^ pressed) & bit) send('button', { ID: of, ...at, B, On: !!(now & bit) })
    pressed = now
  }
  function down(e: PointerEvent, of: number) {
    if (e.button > 2) return // back and forward come through the window
    e.preventDefault() // the keyboard stays where it is
    ;(e.currentTarget as HTMLElement).setPointerCapture(e.pointerId)
    keys.focus({ preventScroll: true })
    held(e)
    give()
    pointer(e, of)
  }
  function leave() {
    if (!pressed && !popups.length) send('move', { ID: id, X: -3, Y: -3 })
  }
  let turned = { x: 0, y: 0 }
  function wheel(e: WheelEvent, of: number) {
    e.preventDefault()
    const at = where(e, of), unit = e.deltaMode === 1 ? 33 : e.deltaMode === 2 ? 300 : 1
    turned.x += e.deltaX * unit
    turned.y += e.deltaY * unit
    for (const [axis, less, more] of [['y', 4, 5], ['x', 6, 7]] as const) {
      const steps = Math.trunc(turned[axis] / 60)
      if (steps) send('wheel', { ID: of, ...at, B: steps < 0 ? less : more, W: Math.min(Math.abs(steps), 10) })
      turned[axis] -= steps * 60
    }
  }
  const wheels = (of: number) => (el: HTMLElement) => {
    const f = (e: WheelEvent) => wheel(e, of)
    el.addEventListener('wheel', f, { passive: false })
    return () => el.removeEventListener('wheel', f)
  }

  // --- the keyboard
  const on = new Map<string, string>() // the keys that are down
  /** A click on the title bar must not take the keyboard away. */
  function left() {
    if (!active || !document.hasFocus()) return
    release()
    setTimeout(() => {
      const now = document.activeElement
      if (active && (!now || now === document.body || Number(now.closest<HTMLElement>('[data-win]')?.dataset.win) === win.id)) keys?.focus({ preventScroll: true })
    })
  }
  /** A click anywhere else closes menus. */
  function outside(e: PointerEvent) {
    if (popups.length && !box.contains(e.target as Node)) send('blur')
  }
  let paste: { timer: ReturnType<typeof setTimeout>; go: () => void } | null = null
  const key = (Code: string, Sym: number, On: boolean) => send('key', { ID: id, Code, Sym, On })
  function release() {
    on.clear()
    pressed = 0
    send('up')
  }
  function up(code: string) {
    if (on.delete(code)) key(code, 0, false)
  }
  /** Keys that were let go somewhere else. */
  function held(e: { ctrlKey: boolean; shiftKey: boolean; altKey: boolean; metaKey: boolean }) {
    for (const [code, name] of on)
      if ((name === 'Control' && !e.ctrlKey) || (name === 'Shift' && !e.shiftKey) || (name === 'Alt' && !e.altKey) || (name === 'Meta' && !e.metaKey)) up(code)
  }
  function press(e: KeyboardEvent) {
    if (e.isComposing || e.keyCode === 229) return
    give()
    const code = e.code || e.key
    if (!(e.key in { Control: 1, Shift: 1, Alt: 1, Meta: 1 })) held(e)
    // AltGr is Ctrl and Alt on Windows. The character is what counts.
    if (e.getModifierState('AltGraph')) for (const [c, name] of on) if (name === 'Control' || name === 'Alt') up(c)
    const sym = symbol(e, mac)
    if (!sym) return // an accent, or a phone: the text comes later
    const tap = () => {
      key(code, sym, true)
      // While Command is held, a Mac doesn't tell when a key is let go.
      if (e.metaKey && e.key !== 'Meta') key(code, sym, false)
      else on.set(code, e.key)
    }
    const ctrl = e.ctrlKey || (mac && e.metaKey)
    if (((ctrl && !e.altKey && e.code === 'KeyV') || (e.shiftKey && e.key === 'Insert')) && !e.repeat) {
      // The browser only hands over the clipboard with its own paste, which follows.
      const go = () => {
        clearTimeout(paste?.timer)
        paste = null
        tap()
        up(code)
      }
      paste = { go, timer: setTimeout(go, 200) }
      return
    }
    e.preventDefault()
    e.stopPropagation()
    tap()
  }
  function pasted(e: ClipboardEvent) {
    e.preventDefault()
    const text = e.clipboardData?.getData('text/plain')
    if (text) send('clip', { Text: text })
    paste?.go()
  }
  /** Text of an input method, an accent or the keyboard of a phone. */
  function typed() {
    const Text = keys.value
    keys.value = ''
    const text = extra ? extra.take(Text) : Text
    if (text) send('text', { ID: id, Text: text })
  }
</script>

<svelte:window onblur={release} onpointerdowncapture={outside} />
<!-- svelte-ignore a11y_no_static_element_interactions -->
<div class="gui" bind:this={box} oncontextmenu={(e) => (e.preventDefault(), e.stopPropagation())}>
  <textarea bind:this={keys} class="keys" aria-label={win.title} autocomplete="off" autocapitalize="off" spellcheck="false" onkeydown={press} onkeyup={(e) => up(e.code || e.key)} onpaste={pasted}
    oninput={(e) => !(e as unknown as InputEvent).isComposing && typed()} oncompositionend={typed} onblur={left}></textarea>
  <div class="view" style:cursor={gui.cursor} onpointerdown={(e) => down(e, id)} onpointermove={(e) => pointer(e, id)} onpointerup={(e) => pointer(e, id)} onpointercancel={(e) => pointer(e, id)} oncontextmenu={(e) => hold(e, id)} onpointerleave={leave} {@attach wheels(id)} {@attach show(id)}></div>
  {#if view}
    {#each popups as p (p.id)}
      <div class="popup" style:cursor={gui.cursor} style:left="{Math.round((p.v.x - view.x) * mag())}px" style:top="{Math.round((p.v.y - view.y) * mag())}px"
        onpointerdown={(e) => down(e, p.id)} onpointermove={(e) => pointer(e, p.id)} onpointerup={(e) => pointer(e, p.id)} onpointercancel={(e) => pointer(e, p.id)} oncontextmenu={(e) => hold(e, p.id)} {@attach wheels(p.id)} {@attach show(p.id)}></div>
    {/each}
  {/if}
</div>
{#if more}<Keys bind:this={extra} to={() => keys} />{/if}

<style>
  .gui { position: relative; flex: 1; min-height: 0; }
  .view { position: absolute; inset: 0; overflow: auto; touch-action: none; }
  .popup { position: absolute; z-index: 1; touch-action: none; }
  .gui :global(canvas) { display: block; image-rendering: pixelated; }
  .keys, .keys:focus { position: absolute; left: 50%; bottom: 0; width: 1px; height: 1px; min-height: 0; padding: 0; border: 0; opacity: 0; outline: 0; resize: none; overflow: hidden; box-shadow: none; }
</style>
