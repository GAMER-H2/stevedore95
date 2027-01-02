<script lang="ts">
  import { t, tr } from '../../lib/i18n'
  import { untrack } from 'svelte'
  import { FitAddon } from '@xterm/addon-fit'
  import { WebLinksAddon } from '@xterm/addon-web-links'
  import { Terminal } from '@xterm/xterm'
  import '@xterm/xterm/css/xterm.css'
  import { copy } from '../../lib/viewer/viewer.svelte'
  import { q, ticket } from '../../lib/api'
  import { showMenu } from '../../ui/menu.svelte'
  import { withSuper } from '../../lib/keyboard'
  import { prompt } from '../../lib/dialogs.svelte'
  import { scale } from '../../lib/look/scale.svelte'
  import { endShell, live, newShell } from '../../lib/live.svelte'
  import { Bar } from '../../lib/look/scrollbars'
  import { fling, tapped } from '../../lib/touch'
  import { close, wm, type Win } from '../../lib/windows/wm.svelte'
  import Keys from '../../ui/Keys.svelte'
  let { win, kind = 'host', id = '', args = {}, shell: before, back, done }: { win: Win; kind?: 'host' | 'exec' | 'logs' | 'upgrade' | 'program' | 'agent'; id?: string; /** What an agent's terminal is for. */ args?: Record<string, string>; /** What the server calls it. It goes on while no browser shows it. */ shell?: string; /** An upgrade that was there before. */ back?: boolean; done?: () => void } = $props()
  let el: HTMLElement
  let ended = $state(false)
  let term: Terminal
  const bar = new Bar(true, () => {
    const b = term?.buffer.active
    return b ? { at: b.viewportY, view: term.rows, all: b.baseY + term.rows } : { at: 0, view: 1, all: 1 }
  }, (to) => term.scrollToLine(Math.max(0, Math.round(to))), () => 1)
  let refit = () => {}
  let ws: WebSocket | undefined
  let gone = false
  // --- a terminal goes on without its window: what it printed comes again, in the size it had then
  // svelte-ignore state_referenced_locally
  const lasts = kind !== 'logs' && kind !== 'upgrade' && args.do !== 'login'
  // svelte-ignore state_referenced_locally
  let shell = before ?? (lasts ? newShell() : ''), again = !!before || !!back
  let over = $state(false) // the upgrade
  // svelte-ignore state_referenced_locally
  if (lasts) win.props.shell = shell
  // svelte-ignore state_referenced_locally
  win.keep = () => (kind === 'logs' || lasts ? { kind, id, args, shell } : kind === 'upgrade' && !over ? { kind, back: true } : null)
  // svelte-ignore state_referenced_locally
  win.closed = () => shell && endShell(shell)
  let replaying = false
  let tries = 0
  let typed = false // since connecting

  // --- links and the right mouse button
  const mac = /Mac|iP(hone|ad)/.test(navigator.platform)
  let link = $state('') // under the mouse
  let opened = 0
  function openLink(url: string) {
    if (!/^https?:\/\//i.test(url) || performance.now() - opened < 500) return
    opened = performance.now()
    window.open(url, '_blank', 'noopener,noreferrer')
  }
  const links = {
    activate: (e: MouseEvent, url: string) => void ((e.ctrlKey || e.metaKey || tapped()) && openLink(url)),
    hover: (_: MouseEvent, url: string) => void (link = url),
    leave: () => void (link = ''),
  }
  function menu(e: MouseEvent) {
    // On a Mac, a click with Ctrl is a right click.
    if (link && e.ctrlKey) return e.preventDefault(), openLink(link)
    // Browsers let a page paste only over HTTPS. Without it, their own menu can.
    const board = 'readText' in (navigator.clipboard ?? {}) ? navigator.clipboard : null
    if (!board && !tapped()) return
    if (tapped() && !term.hasSelection()) word(e)
    const url = link, text = term.getSelection()
    const back = () => term.focus()
    showMenu(e, [
      ...(url ? [{ label: t`Open Link`, bold: true, run: () => openLink(url) }, { label: t`Copy Link`, run: () => (copy(url), back()) }, null] : []),
      { label: t`Copy`, disabled: !text, run: () => (copy(text), back()) },
      { label: board ? t`Paste` : t`Paste...`, disabled: kind === 'logs' || ended, run: () => (board ? board.readText() : prompt(t`Hold the field to paste the text there.`, t`Paste`)).then((s) => s && term.paste(s), () => {}).finally(back) },
      null,
      { label: t`Select All`, run: () => (term.selectAll(), back()) },
    ])
  }

  // --- fingers
  let keys = $state<ReturnType<typeof Keys>>()
  /** Chooses the word under the finger, so that it can be copied. */
  function word(e: MouseEvent) {
    const r = el.querySelector('.xterm-screen')!.getBoundingClientRect(), b = term.buffer.active
    const x = Math.floor(((e.clientX - r.left) / r.width) * term.cols), y = b.viewportY + Math.floor(((e.clientY - r.top) / r.height) * term.rows)
    const line = b.getLine(y), blank = (i: number) => !line?.getCell(i) || /^\s*$/.test(line.getCell(i)!.getChars()) && line.getCell(i)!.getWidth() > 0
    if (blank(x)) return
    let from = x, to = x
    while (from > 0 && !blank(from - 1)) from--
    while (to < term.cols - 1 && !blank(to + 1)) to++
    term.select(from, y, to - from + 1)
  }
  let rest = 0
  const scroll = fling((way, e) => {
    if (!term) return
    const row = el.querySelector('.xterm-screen')!.getBoundingClientRect().height / term.rows
    rest += way / row
    const lines = Math.trunc(rest)
    rest -= lines
    if (!lines) return
    if (term.buffer.active.type === 'normal' && term.modes.mouseTrackingMode === 'none') return term.scrollLines(lines)
    // Programs such as less and htop scroll by themselves, as they do with a wheel.
    const to = el.querySelector('.xterm-screen')!
    for (let i = Math.min(Math.abs(lines), term.rows); i; i--) to.dispatchEvent(new WheelEvent('wheel', { deltaY: Math.sign(lines), deltaMode: 1, clientX: e.clientX, clientY: e.clientY, bubbles: true, cancelable: true }))
  })

  function told(m: { cols?: number; rows?: number; live?: boolean; anew?: boolean }) {
    if (m.anew) term.write(`\r\n\x1b[90m[${t`The terminal from before has ended. This is a new one.`}]\x1b[0m\r\n`)
    else if (m.cols && m.rows) {
      replaying = true
      term.reset()
      term.resize(m.cols, m.rows)
    } else if (m.live) {
      term.write('', () => {
        replaying = false
        refit()
        size()
      })
    }
  }
  const size = () => ws?.readyState === WebSocket.OPEN && !replaying && ws.send(JSON.stringify({ cols: term.cols, rows: term.rows }))

  async function connect() {
    ended = false
    typed = false
    replaying = false
    try {
      const pass = await ticket()
      if (gone) return
      const scheme = location.protocol === 'https:' ? 'wss' : 'ws'
      const sock = new WebSocket(`${scheme}://${location.host}/api/terminal?ticket=${pass}&kind=${kind}&id=${q(id)}&${new URLSearchParams(args)}&cols=${term.cols}&rows=${term.rows}${shell ? `&session=${live.session}&shell=${shell}` : ''}${again && (shell || kind === 'upgrade') ? '&again=1' : ''}`)
      ws = sock
      sock.binaryType = 'arraybuffer'
      sock.onmessage = (e) => {
        tries = 0
        again = true
        if (typeof e.data === 'string') told(JSON.parse(e.data))
        else term.write(new Uint8Array(e.data))
      }
      sock.onclose = (e) => {
        if (gone) return
        // Left with exit, logout or Ctrl+D. A session that ends by itself stays open to show why.
        if (kind === 'upgrade' && e.reason) over = true
        if (kind === 'upgrade' && e.reason === 'ended') return void done?.() // it says itself how it went
        if (typed && e.reason === 'ended' && kind !== 'logs') return void close(win)
        // The connection was lost, or the server restarts.
        if (shell && !e.reason && again && ++tries < 60) return void setTimeout(() => gone || connect(), Math.min(500 * tries, 5000))
        term.write(`\r\n\x1b[90m[${e.reason && e.reason !== 'ended' ? tr(e.reason) : t`Session ended`}]\x1b[0m\r\n`)
        ended = true
      }
    } catch (e) {
      if (shell && again && ++tries < 60) return void setTimeout(() => gone || connect(), Math.min(500 * tries, 5000))
      term.write(`\r\n[${(e as Error).message}]\r\n`)
      ended = true
    }
  }

  function anew() {
    term.reset()
    if (shell) {
      endShell(shell)
      win.props.shell = shell = newShell()
    }
    again = kind === 'upgrade' && !over
    connect()
  }

  // The terminal measures in browser pixels, so it is kept out of the page's own scaling.
  const font = () => ({ fontFamily: `${scale.mono.family}, "DejaVu Sans Mono", Menlo, Consolas, monospace`, fontSize: scale.mono.size * scale.z })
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
      linkHandler: links, macOptionIsMeta: scale.touch, // an iPad says that it is a Mac
      overviewRuler: { width: 1 }, // the space for its own scroll bar, which isn't used
    })
    const fit = new FitAddon()
    term.loadAddon(fit)
    term.loadAddon(new WebLinksAddon(links.activate, links))
    term.open(el)
    if (kind === 'logs') term.textarea!.inputMode = 'none' // no keyboard on a phone
    refit = () => {
      if (!el?.offsetWidth || replaying) return
      fit.fit()
      bar.update()
    }
    refit()
    // It leaves out Super, which only phones can press here: on computers, that key is for the system.
    term.attachCustomKeyEventHandler((e) => {
      const code = !e.isTrusted && e.type === 'keydown' && e.metaKey && withSuper(e)
      if (code) term.input(code)
      return !code
    })
    const enc = new TextEncoder()
    term.onData((text) => {
      if (kind === 'logs' || replaying || ws?.readyState !== WebSocket.OPEN) return
      const d = keys ? keys.take(text) : text
      if (!d) return
      // xterm also answers questions from programs here; those start with Escape.
      if (!d.startsWith('\x1b')) typed = true
      ws.send(enc.encode(d))
    })
    term.onRender(() => bar.update())
    term.onResize(size)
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
  $effect(() => {
    // A click on the title bar gives the keyboard to the window.
    const frame = el.closest('[data-win]')!
    const back = (e: Event) => e.target === frame && term?.focus()
    frame.addEventListener('focusin', back)
    return () => frame.removeEventListener('focusin', back)
  })
</script>

<!-- svelte-ignore a11y_no_static_element_interactions -->
<div class="term" oncontextmenu={menu} title={link ? (mac ? t`Command+click to open ${link}` : t`Ctrl+click to open ${link}`) : undefined}><div class="fit" style:zoom={1 / scale.z} bind:this={el} {@attach scroll}></div><div class="side" onwheel={(e) => term?.scrollLines(Math.sign(e.deltaY) * 3)} {@attach (at) => at.append(bar.el)}></div></div>
{#if ended && !(back && over)}
  <div class="row end" style="padding: 4px"><button onclick={anew}>{t`Reconnect`}</button></div>
{:else if scale.touch && kind !== 'logs'}<Keys bind:this={keys} to={() => term?.textarea} />{/if}

<style>
  .term { flex: 1; min-height: 0; background: #000; box-shadow: var(--sunken); padding: 3px 2px 2px 4px; overflow: hidden; display: flex; }
  /* The size is measured here, without the space around it. */
  .fit { flex: 1; min-width: 0; height: 100%; overflow: hidden; } .fit, .fit :global(*) { touch-action: none; }
  .term :global {
    .xterm { height: 100%; }
    .scrollbar, .shadow { display: none !important; }
  }
  .side { display: flex; margin-top: calc(2px - 3px); }
</style>
