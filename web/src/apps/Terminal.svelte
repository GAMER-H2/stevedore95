<script lang="ts">
  import { FitAddon } from '@xterm/addon-fit'
  import { Terminal } from '@xterm/xterm'
  import '@xterm/xterm/css/xterm.css'
  import { q, ticket } from '../lib/api'
  import { wm, type Win } from '../lib/wm.svelte'
  let { win, kind = 'host', id = '' }: { win: Win; kind?: 'host' | 'exec' | 'logs'; id?: string } = $props()
  let el: HTMLElement
  let ended = $state(false)
  let term: Terminal
  let ws: WebSocket | undefined
  let gone = false

  async function connect() {
    ended = false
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
        term.write(`\r\n\x1b[90m[${e.reason && e.reason !== 'ended' ? e.reason : 'Session ended'}]\x1b[0m\r\n`)
        ended = true
      }
    } catch (e) {
      term.write(`\r\n[${(e as Error).message}]\r\n`)
      ended = true
    }
  }

  $effect(() => {
    term = new Terminal({
      fontFamily: '"Lucida Console", Menlo, Consolas, "DejaVu Sans Mono", monospace', fontSize: 13, cursorBlink: true, scrollback: 10000,
      convertEol: kind === 'logs', disableStdin: kind === 'logs',
      theme: { background: '#000000', foreground: '#c0c0c0', cursor: '#c0c0c0', selectionBackground: '#0000aa' },
    })
    const fit = new FitAddon()
    term.loadAddon(fit)
    term.open(el)
    fit.fit()
    const enc = new TextEncoder()
    term.onData((d) => kind !== 'logs' && ws?.readyState === WebSocket.OPEN && ws.send(enc.encode(d)))
    term.onResize(({ cols, rows }) => ws?.readyState === WebSocket.OPEN && ws.send(JSON.stringify({ cols, rows })))
    const ro = new ResizeObserver(() => el.offsetWidth && fit.fit())
    ro.observe(el)
    connect()
    return () => {
      gone = true
      ro.disconnect()
      ws?.close()
      term.dispose()
    }
  })
  $effect(() => {
    if (wm.active === win.id) term?.focus()
  })
</script>

<div class="term" bind:this={el}></div>
{#if ended}
  <div class="row end" style="padding: 4px"><button onclick={() => (term.reset(), connect())}>Reconnect</button></div>
{/if}

<style>
  .term { flex: 1; min-height: 0; background: #000; box-shadow: var(--sunken); padding: 4px; }
  .term :global(.xterm) { height: 100%; }
</style>
