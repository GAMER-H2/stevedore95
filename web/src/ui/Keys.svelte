<script lang="ts">
  // The keys that the keyboard of a phone doesn't have, for the bottom of a window. Ctrl, Alt, Shift and Super stay
  // down for one other key, which can also be one of the phone's own: those come through `take`.
  import { t } from '../lib/i18n'
  import { keyFor, named, press, type Mods, type Press } from '../lib/keyboard'
  let { to }: { /** What has the keyboard focus in the window. */ to: () => HTMLElement | undefined } = $props()

  const up: Mods = { ctrlKey: false, altKey: false, shiftKey: false, metaKey: false }
  let mods = $state({ ...up })
  let more = $state(false)
  let busy = false
  const UP = 'M4 0h1v1h1v1h1v1h1v1h1v1H0V4h1V3h1V2h1V1h1z', DOWN = 'M0 0h9v1H8v1H7v1H6v1H5v1H4V4H3V3H2V2H1V1H0z', LEFT = 'M4 0h1v9H4V8H3V7H2V6H1V5H0V4h1V3h1V2h1V1h1z', RIGHT = 'M0 0h1v1h1v1h1v1h1v1h1v1H4v1H3v1H2v1H1v1H0z'
  type Key = { label: string; key?: string; art?: string; mod?: keyof Mods }
  const more_: Key = { label: 'Fn' }
  const first: Key[] = [
    { label: t`Esc`, key: 'Escape' }, { label: t`Tab`, key: 'Tab' }, { label: t`#key Home`, key: 'Home' }, { label: t`Up`, key: 'ArrowUp', art: UP }, { label: t`#key End`, key: 'End' }, { label: t`PgUp`, key: 'PageUp' }, { label: t`Del`, key: 'Delete' }, more_,
    { label: t`Ctrl`, mod: 'ctrlKey' }, { label: 'Alt', mod: 'altKey' }, { label: t`Left`, key: 'ArrowLeft', art: LEFT }, { label: t`Down`, key: 'ArrowDown', art: DOWN }, { label: t`Right`, key: 'ArrowRight', art: RIGHT }, { label: t`PgDn`, key: 'PageDown' }, { label: t`#key Shift`, mod: 'shiftKey' }, { label: 'Super', mod: 'metaKey' },
  ]
  const f = (from: number): Key[] => [0, 1, 2, 3, 4, 5].map((i) => ({ label: `F${from + i}`, key: `F${from + i}` }))
  const second: Key[] = [...f(1), { label: t`Ins`, key: 'Insert' }, more_, ...f(7), { label: '|', key: '|' }, { label: '~', key: '~' }]

  function send(p: Press, keep = false) {
    const el = to(), now = { ...mods }
    if (!keep) mods = { ...up }
    busy = true
    if (el) press(el, p, now)
    busy = false
  }
  /** Text from the phone's own keyboard. Gives back what is left to type, which is nothing if it was a shortcut. */
  export function take(text: string): string {
    const others = mods.ctrlKey || mods.altKey || mods.metaKey
    if (busy || !(others || mods.shiftKey) || [...text].length !== 1) return text
    const p = keyFor(text)
    if (p && (others || p.key.length > 1)) return send(p), ''
    const shift = mods.shiftKey
    mods = { ...up }
    return shift ? text.toUpperCase() : text
  }

  // Held down, a key repeats.
  let timer = 0
  const stop = () => {
    clearTimeout(timer)
    if (timer) mods = { ...up }
    timer = 0
  }
  $effect(() => () => clearTimeout(timer))
  function down(k: Key) {
    if (k === more_) return void (more = !more)
    if (k.mod) return void (mods[k.mod] = !mods[k.mod])
    const act = () => send(k.key!.length === 1 ? keyFor(k.key!)! : named(k.key!), true)
    act()
    const again = () => (act(), (timer = window.setTimeout(again, 50)))
    timer = window.setTimeout(again, 400)
  }
</script>

<!-- The focus stays where it is, and so does the phone's keyboard. -->
<div class="keys" role="toolbar" tabindex="-1" aria-label={t`Keys`} onmousedown={(e) => e.preventDefault()}>
  {#each more ? second : first as k (k.label)}
    {const on = $derived(k === more_ ? more : !!k.mod && mods[k.mod])}
    <button class={{ on }} aria-label={k.label} aria-pressed={k.mod || k === more_ ? on : undefined} onpointerdown={(e) => e.button || down(k)} onpointerup={stop} onpointercancel={stop} onclick={(e) => e.detail || (down(k), stop())}>
      {#if k.art}<svg class="px" width={k.art === LEFT || k.art === RIGHT ? 5 : 9} height={k.art === LEFT || k.art === RIGHT ? 9 : 5}><path d={k.art} /></svg>{:else}{k.label}{/if}
    </button>
  {/each}
</div>

<style>
  .keys { flex: none; display: grid; grid-template-columns: repeat(8, minmax(0, 1fr)); gap: 2px; padding: 3px 1px 1px; background: var(--face); touch-action: none; }
  .keys button, .keys button:not(:disabled):active { min-width: 0; height: 36px; padding: 0; overflow: hidden; touch-action: none; }
  /* Held on its side, a phone has room for one row but not for two. */
  :global(.h450:not(.w620)) .keys { grid-template-columns: repeat(16, minmax(0, 1fr)); } :global(.h450) .keys button, :global(.h450) .keys button:not(:disabled):active { height: 32px; }
</style>
