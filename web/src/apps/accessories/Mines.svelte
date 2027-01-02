<script lang="ts">
  import { t } from '../../lib/i18n'
  import { d } from '../../lib/look/scale.svelte'
  import { play } from '../../lib/sounds.svelte'
  import { get, post } from '../../lib/api'
  import { showError } from '../../lib/dialogs.svelte'
  import { chord, dig, flag, left, levels, newGame, over, type Game, type Level } from '../../lib/mines'
  import { claim } from '../../lib/touch'
  import { wm, type Win } from '../../lib/windows/wm.svelte'
  import { showMenu } from '../../ui/menu.svelte'
  let { win, game, time = 0 }: { win: Win; /** One that was begun before. */ game?: Game; time?: number } = $props()

  type Times = Record<Level, { name: string; time: number; mine: boolean }[]>
  const names = Object.keys(levels) as Level[]
  const saved = localStorage.getItem('s95-mines') as Level
  let level = $state<Level>(names.includes(saved) ? saved : 'beginner')
  // svelte-ignore state_referenced_locally
  let g = $state(game ?? newGame(levels[level]))
  // svelte-ignore state_referenced_locally
  let now = $state(time)
  // svelte-ignore state_referenced_locally
  let began = performance.now() - time // it waits while nobody looks
  // svelte-ignore state_referenced_locally
  win.keep = () => ({ game: g, time: Math.round(now / 10_000) * 10_000 })
  let pressed = $state(-1)
  let times = $state<Times | null>(null)
  let news = $state('')

  function start(l = level) {
    level = l
    localStorage.setItem('s95-mines', l)
    g = newGame(levels[l])
    now = 0
    times = null
    news = ''
  }
  $effect(() => {
    if (g.state !== 'playing') return
    const t = setInterval(() => (now = performance.now() - began), 100)
    return () => clearInterval(t)
  })
  const secs = $derived(Math.min(999, g.state === 'new' ? 0 : Math.floor(now / 1000) + 1))

  function act(fn: () => void) {
    const before = g.state
    if (before === 'new') began = performance.now()
    fn()
    if (g.state !== before && over(g)) now = performance.now() - began
    if (g.state === 'won' && before !== 'won') won(level, Math.max(1, Math.round(now)))
  }
  async function won(l: Level, time: number) {
    play('won')
    try {
      const old = (await get<Times>('/mines'))[l]
      const mine = old.find((s) => s.mine)
      const all = await post<Times>('/mines', { level: l, time })
      if (mine && mine.time <= time) return
      news = !old[0] || time < old[0].time ? t`The fastest ${levels[l].name} time on this server!` : t`Your best time so far!`
      times = all
    } catch (e) {
      showError(e, t`Minesweeper`)
    }
  }
  const show = () => ((news = ''), get<Times>('/mines').then((all) => (times = all), (e) => showError(e, t`Minesweeper`)))

  // Left opens, right flags; on touch screens a long press flags.
  const cellAt = (e: MouseEvent) => {
    const el = document.elementFromPoint(e.clientX, e.clientY)
    return el?.parentElement === grid ? Number((el as HTMLElement).dataset.i) : -1
  }
  let grid = $state<HTMLElement>()
  function down(e: PointerEvent) {
    const i = cellAt(e)
    if (i < 0 || over(g)) return
    if (e.button === 2) return act(() => flag(g, i))
    if (e.button !== 0) return
    grid!.setPointerCapture(e.pointerId)
    pressed = i
  }
  function hold(e: MouseEvent) {
    e.preventDefault()
    e.stopPropagation()
    const i = cellAt(e)
    if (i >= 0 && !over(g) && claim()) act(() => flag(g, i))
  }
  function move(e: PointerEvent) {
    if (pressed < 0) return
    const i = cellAt(e)
    if (e.pointerType !== 'touch') pressed = i < 0 ? -2 : i
  }
  function lift(e: PointerEvent) {
    const i = pressed
    pressed = -1
    if (e.type === 'pointercancel' || i < 0 || cellAt(e) !== i || e.button !== 0) return
    act(() => (g.cells[i]!.open ? chord(g, i) : dig(g, i)))
  }

  const face = $derived(g.state === 'won' ? 'won' : g.state === 'lost' ? 'lost' : pressed >= 0 ? 'oh' : 'ok')
  // Arrow keys move, Space opens, F flags.
  let cursor = $state(-1)
  function key(e: KeyboardEvent) {
    if (e.ctrlKey || e.altKey || e.metaKey) return
    const step = { ArrowLeft: -1, ArrowRight: 1, ArrowUp: -g.w, ArrowDown: g.w }[e.key]
    if (e.key === 'F2') start()
    else if (e.key === 'Escape' && times) times = null
    else if (step) {
      const to = cursor + step
      if (cursor < 0) cursor = 0
      else if (to >= 0 && to < g.cells.length && (Math.abs(step) > 1 || Math.floor(to / g.w) === Math.floor(cursor / g.w))) cursor = to
    } else if (e.key === ' ' && cursor >= 0) act(() => (g.cells[cursor]!.open ? chord(g, cursor) : dig(g, cursor)))
    else if (e.key.toLowerCase() === 'f' && cursor >= 0) act(() => flag(g, cursor))
    else return
    e.preventDefault()
  }

  let root = $state<HTMLElement>()
  let board = $state<HTMLElement>()
  $effect(() => {
    if (wm.active === win.id) root?.focus({ preventScroll: true })
  })
  // The window is exactly as large as the board, if the screen allows it.
  $effect(() => {
    void level
    if (!board) return
    const around = board.closest<HTMLElement>('.window')!, view = board.parentElement!
    win.w = Math.min(wm.area.w, board.offsetWidth + around.offsetWidth - view.offsetWidth)
    win.h = Math.min(wm.area.h, board.offsetHeight + around.offsetHeight - view.offsetHeight)
    win.x = Math.max(0, Math.min(win.x, wm.area.w - win.w))
    win.y = Math.max(0, Math.min(win.y, wm.area.h - win.h))
  })
  const menu = (e: MouseEvent) => {
    const r = (e.currentTarget as HTMLElement).getBoundingClientRect()
    showMenu({ clientX: r.left, clientY: r.bottom, preventDefault() {}, stopPropagation: () => e.stopPropagation() }, [
      { label: t`New  (F2)`, run: () => start() }, null,
      ...names.map((l) => ({ label: levels[l].name, bold: l === level, run: () => start(l) })), null,
      { label: t`Best Times...`, run: show },
    ])
  }
  const SEG = ['M2 0h9l-2 2H4z', 'M12 1v9l-1 1-1-1V3z', 'M12 12v9l-2-2v-6l1-1z', 'M2 22h9l-2-2H4z', 'M1 12v9l2-2v-6l-1-1z', 'M1 1v9l1 1 1-1V3z', 'M3 11l1-1h5l1 1-1 1H4z']
  const LIT: Record<string, number[]> = { 0: [0, 1, 2, 3, 4, 5], 1: [1, 2], 2: [0, 1, 6, 4, 3], 3: [0, 1, 6, 2, 3], 4: [5, 6, 1, 2], 5: [0, 5, 6, 2, 3], 6: [0, 5, 4, 3, 2, 6], 7: [0, 1, 2], 8: [0, 1, 2, 3, 4, 5, 6], 9: [0, 1, 2, 3, 5, 6], '-': [6] }
  const digits = (n: number) => (n < 0 ? '-' + String(Math.min(99, -n)).padStart(2, '0') : String(Math.min(999, n)).padStart(3, '0'))
  /** The numbers, drawn with pixels. */
  const numbers = ['', '000110000/001110000/011110000/000110000/000110000/000110000/000110000/000110000/011111100/011111100', '011111110/111111111/110000111/000000111/000111110/001111100/011100000/111000000/111111111/111111111',
    '111111110/111111111/000000111/000000111/001111110/001111110/000000111/000000111/111111111/111111110', '000111011/000111011/001110011/001110011/011111111/011111111/000000111/000000111/000000111/000000111',
    '111111111/111111111/111000000/111000000/111111110/111111111/000000111/000000111/111111111/111111110', '011111110/111111110/111000000/111000000/111111110/111111111/111000111/111000111/111111111/011111110',
    '111111111/111111111/000000111/000000111/000001110/000001110/000011100/000011100/000111000/000111000', '011111110/111111111/111000111/111000111/011111110/011111110/111000111/111000111/111111111/011111110',
  ].map((g) => g.split('/').map((r, y) => [...r.matchAll(/1+/g)].map((m) => `M${m.index} ${y}h${m[0].length}v1h-${m[0].length}z`).join('')).join(''))
</script>

{#snippet led(n: number, label: string)}
  <span class="led" role="img" aria-label="{label}: {n}">{#each digits(n) as d, i (i)}<svg class="px" width="13" height="23">{#each SEG as s, k (k)}<path d={s} fill={LIT[d]!.includes(k) ? '#f00' : '#380000'} />{/each}</svg>{/each}</span>
{/snippet}
{#snippet mine()}<svg class="px" width="13" height="13"><path d="M6 0h1v2h2v1h1v1h1v2h2v1h-2v2h-1v1H9v1H7v2H6v-2H4v-1H3V9H2V7H0V6h2V4h1V3h1V2h2z" /><path d="M2 2h1v1H2zM10 2h1v1h-1zM2 10h1v1H2zM10 10h1v1h-1z" /><path fill="#fff" d="M4 4h2v2H4z" /></svg>{/snippet}

<!-- svelte-ignore a11y_no_noninteractive_tabindex, a11y_no_noninteractive_element_interactions -->
<div class="game" bind:this={root} tabindex="0" role="application" aria-label={t`Minesweeper`} onkeydown={key}>
  <div class="gamebar"><button class="tool" onclick={menu}>{t`Game`}</button></div>
  <div class="scroll">
    <div class="board" bind:this={board}>
      <div class="top">
        {@render led(left(g), t`Mines left`)}
        <button class="face" aria-label={t`New game`} onclick={() => start()}>
          <svg class="px" width="17" height="17">
            <path d="M6 0h5v1h2v1h2v2h1v2h1v5h-1v2h-1v2h-2v1h-2v1H6v-1H4v-1H2v-2H1v-2H0V6h1V4h1V2h2V1h2z" /><path fill="#ff0" d="M6 1h5v1h2v2h2v2h1v5h-1v2h-2v2h-2v1H6v-1H4v-2H2v-2H1V6h1V4h2V2h2z" />
            {#if face === 'won'}<path d="M3 5h11v1H3zM4 6h4v2H4zM9 6h4v2H9zM2 6h1v1H2zM14 6h1v1h-1zM5 11h1v1H5zM11 11h1v1h-1zM6 12h5v1H6z" />
            {:else if face === 'lost'}<path d="M4 5h1v1H4zM6 5h1v1H6zM5 6h1v1H5zM4 7h1v1H4zM6 7h1v1H6zM10 5h1v1h-1zM12 5h1v1h-1zM11 6h1v1h-1zM10 7h1v1h-1zM12 7h1v1h-1zM6 11h5v1H6zM5 12h1v1H5zM11 12h1v1h-1z" />
            {:else if face === 'oh'}<path d="M5 5h2v2H5zM10 5h2v2h-2zM7 9h3v1H7zM6 10h1v3H6zM10 10h1v3h-1zM7 13h3v1H7z" />
            {:else}<path d="M5 5h2v2H5zM10 5h2v2h-2zM4 10h1v1H4zM12 10h1v1h-1zM5 11h1v1H5zM11 11h1v1h-1zM6 12h5v1H6z" />{/if}
          </svg>
        </button>
        {@render led(secs, t`Seconds`)}
      </div>
      <!-- svelte-ignore a11y_no_static_element_interactions -->
      <div class="grid" bind:this={grid} style:grid-template-columns="repeat({g.w}, {d(20)}px)" onpointerdown={down} onpointermove={move} onpointerup={lift} onpointercancel={lift} oncontextmenu={hold}>
        {#each g.cells as c, i (i)}
          {const shown = $derived(c.open || (g.state === 'lost' && c.mine && !c.flag))}
          <div data-i={i} class={['cell', { open: shown, press: pressed === i && !shown && !c.flag, hit: g.hit === i, cur: cursor === i }]}>
            {#if g.state === 'lost' && c.flag && !c.mine}<span class="wrong">{@render mine()}</span>
            {:else if shown && c.mine}{@render mine()}
            {:else if c.flag}<svg class="px" width="10" height="11"><path fill="#f00" d="M5 0v6H3V5H1V4H0V2h1V1h2V0z" /><path d="M5 0h1v8H5zM3 8h5v1H3zM1 9h8v2H1z" /></svg>
            {:else if shown && c.near}<svg class="px n{c.near}" width="9" height="10" role="img" aria-label={String(c.near)}><path fill="currentColor" d={numbers[c.near]} /></svg>{/if}
          </div>
        {/each}
      </div>
    </div>
  </div>
  {#if times}
    <div class="times panel" role="dialog" aria-label={t`Best times`}>
      <b>{t`Fastest Mine Sweepers`}</b>
      {#if news}<p class="news">{news}</p>{/if}
      <div class="table">
        {#each names as l (l)}
          <i>{levels[l].name}</i>
          {#each times[l].slice(0, 3) as s (s.name)}<span class={['who', { me: s.mine }]}>{s.name}</span><span class="t">{(s.time / 1000).toFixed(1)}</span>{:else}<span class="muted none">{t`No times yet`}</span>{/each}
        {/each}
      </div>
      <button class="default" onclick={() => (times = null)}>{t`OK`}</button>
    </div>
  {/if}
</div>

<style>
  .game { flex: 1; min-height: 0; display: flex; flex-direction: column; position: relative; outline: 0; }
  .gamebar { height: 21px; flex: none; background: var(--face); } .gamebar button { min-height: 20px; padding: 2px 6px; }
  .scroll { flex: 1; min-height: 0; overflow: auto; display: grid; place-content: start center; }
  .board { padding: 6px; background: var(--face); box-shadow: inset 2px 2px var(--hi); width: max-content; }
  .top { display: flex; justify-content: space-between; align-items: center; padding: 4px 6px; margin-bottom: 6px; box-shadow: inset 2px 2px var(--shadow), inset -2px -2px var(--hi); height: 37px; }
  .led { display: flex; background: #000; box-shadow: var(--thin); padding: 1px; }
  .face, .face:not(:disabled):active { min-width: 0; width: 26px; height: 26px; padding: 0; }
  .grid { display: grid; border: 3px solid; border-color: var(--shadow) var(--hi) var(--hi) var(--shadow); touch-action: pan-x pan-y; -webkit-touch-callout: none; }
  .cell { width: 20px; height: 20px; display: grid; place-items: center; box-shadow: inset 2px 2px var(--hi), inset -2px -2px var(--shadow); }
  .cell > :global(*) { pointer-events: none; }
  .open, .press { box-shadow: inset 1px 1px var(--shadow); }
  .hit { background: #f00; } .cur { outline: 1px dotted #000; outline-offset: -4px; }
  .n1 { color: #0000ff; } .n2 { color: #008000; } .n3 { color: #ff0000; } .n4 { color: #000080; } .n5 { color: #800000; } .n6 { color: #008080; } .n7 { color: #000; } .n8 { color: #808080; }
  .wrong { display: grid; position: relative; } .wrong::after { content: ''; position: absolute; inset: 0; background: linear-gradient(45deg, transparent 44%, #f00 44% 56%, transparent 56%), linear-gradient(-45deg, transparent 44%, #f00 44% 56%, transparent 56%); }
  .times { position: absolute; left: 50%; top: 50%; translate: -50% -50%; z-index: 1; width: 200px; max-width: calc(100% - 8px); max-height: 100%; overflow: auto; padding: 8px 10px; text-align: center; box-shadow: var(--window); background: var(--face); }
  .news { margin: 4px 0 0; color: #000080; }
  .table { display: grid; grid-template-columns: 1fr auto; gap: 1px 8px; text-align: left; margin: 4px 0 8px; } .table i { grid-column: 1 / -1; margin-top: 4px; font-style: normal; border-bottom: 1px solid var(--shadow); }
  .who { overflow: hidden; text-overflow: ellipsis; } .me { color: #000080; font-weight: 700; } .t { text-align: right; } .none { grid-column: 1 / -1; }
</style>
