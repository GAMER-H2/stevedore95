<script lang="ts">
  import { untrack } from 'svelte'
  import { FitAddon } from '@xterm/addon-fit'
  import { Terminal } from '@xterm/xterm'
  import '@xterm/xterm/css/xterm.css'
  import { q, ticket } from '../lib/api'
  import { d, scale } from '../lib/scale.svelte'
  import { close, wm, type Win } from '../lib/wm.svelte'
  let { win, kind = 'host', id = '', done }: { win: Win; kind?: 'host' | 'exec' | 'logs' | 'upgrade'; id?: string; done?: () => void } = $props()
  let el: HTMLElement
  let ended = $state(false)
  let full = $state(false) // there is something to scroll
  let term: Terminal
  let refit = () => {}
  let ws: WebSocket | undefined
  let gone = false
  let typed = false // since connecting

  async function connect() {
    ended = false
    typed = false
    try {
      const t = await ticket()
      if (gone) return
      const scheme = location.protocol === 'https:' ? 'wss' : 'ws'
      const sock = new WebSocket(`${scheme}://${location.host}/api/terminal?ticket=${t}&kind=${kind}&id=${q(id)}&cols=${term.cols}&rows=${term.rows}`)
      ws = sock
      sock.binaryType = 'arraybuffer'
      sock.onmessage = (e) => term.write(new Uint8Array(e.data as ArrayBuffer))
      sock.onclose = (e) => {
        if (gone) return
        // Left with exit, logout or Ctrl+D. A session that ends by itself stays open to show why.
        if (kind === 'upgrade' && e.reason === 'ended') return void done?.() // it says itself how it went
        if (typed && e.reason === 'ended' && kind !== 'logs') return void close(win)
        term.write(`\r\n\x1b[90m[${e.reason && e.reason !== 'ended' ? e.reason : 'Session ended'}]\x1b[0m\r\n`)
        ended = true
      }
    } catch (e) {
      term.write(`\r\n[${(e as Error).message}]\r\n`)
      ended = true
    }
  }

  // The terminal measures in browser pixels, so it is kept out of the page's own scaling.
  const font = () => ({ fontFamily: `"W95 Mono ${scale.em}", "DejaVu Sans Mono", Menlo, Consolas, monospace`, fontSize: 11 * scale.k * scale.z })
  /** Letters are measured once, so their font has to be there. */
  const loaded = (f: ReturnType<typeof font>) => Promise.all(['', 'bold '].map((w) => document.fonts.load(`${w}${f.fontSize}px ${f.fontFamily}`, 'W█'))).catch(() => {})

  $effect(() => {
    let stop: (() => void) | undefined
    const f = untrack(font)
    loaded(f).then(() => gone || (stop = start(f)))
    return () => {
      gone = true
      stop?.()
    }
  })
  $effect(() => {
    const f = font()
    if (term) loaded(f).then(() => gone || (Object.assign(term.options, f), refit()))
  })

  function start(f: ReturnType<typeof font>) {
    term = new Terminal({
      ...f, cursorBlink: true, scrollback: 10000,
      convertEol: kind === 'logs', disableStdin: kind === 'logs',
      // The colours of DOS.
      theme: {
        background: '#000000', foreground: '#c0c0c0', cursor: '#c0c0c0', selectionBackground: '#0000aa',
        black: '#000000', red: '#c00000', green: '#00a800', yellow: '#a87000', blue: '#3a5fd9', magenta: '#a800a8', cyan: '#00a8a8', white: '#c0c0c0',
        brightBlack: '#808080', brightRed: '#ff5555', brightGreen: '#55ff55', brightYellow: '#ffff55', brightBlue: '#7a96ff', brightMagenta: '#ff55ff', brightCyan: '#55ffff', brightWhite: '#ffffff',
      },
      overviewRuler: { width: d(16) * scale.z },
    })
    const fit = new FitAddon()
    term.loadAddon(fit)
    term.open(el)
    refit = () => el?.offsetWidth && fit.fit()
    refit()
    const enc = new TextEncoder()
    term.onData((d) => {
      if (kind === 'logs' || ws?.readyState !== WebSocket.OPEN) return
      // xterm also answers questions from programs here; those start with Escape.
      if (!d.startsWith('\x1b')) typed = true
      ws.send(enc.encode(d))
    })
    term.onRender(() => (full = term.buffer.active.baseY > 0))
    term.onResize(({ cols, rows }) => ws?.readyState === WebSocket.OPEN && ws.send(JSON.stringify({ cols, rows })))
    const ro = new ResizeObserver(refit)
    ro.observe(el)
    connect()
    if (wm.active === win.id) term.focus()
    return () => {
      ro.disconnect()
      ws?.close()
      term.dispose()
    }
  }
  $effect(() => {
    if (wm.active === win.id) term?.focus()
  })
</script>

<div class={['term', { full }]}><div class="fit" style:zoom={1 / scale.z} bind:this={el}></div></div>
{#if ended}
  <div class="row end" style="padding: 4px"><button onclick={() => (term.reset(), connect())}>Reconnect</button></div>
{/if}

<style>
  .term { flex: 1; min-height: 0; background: #000; box-shadow: var(--sunken); padding: 3px 2px 2px 4px; overflow: hidden; display: flex; }
  /* The size is measured here, without the space around it. */
  .fit { flex: 1; min-width: 0; height: 100%; overflow: hidden; }
  .term :global {
    .xterm { height: 100%; }
    .scrollbar.vertical { opacity: 1 !important; pointer-events: auto !important; background: repeating-conic-gradient(#fff 0 25%, #c0c0c0 0 50%) 0 0 / 2px 2px !important; }
    .scrollbar.vertical > .slider { background: var(--face) !important; box-shadow: var(--raised); }
    .shadow { display: none !important; }
  }
  .term:not(.full) :global(.slider) { display: none; }
</style>
