<script lang="ts">
  // The window of a program that others made. Its page runs in a frame that can't reach the desktop, except by
  // the messages answered here (public/stevedore95.js is the other side).
  import { get, post, put, q } from '../../lib/api'
  import { alert, confirm, prompt } from '../../lib/dialogs.svelte'
  import { language, languages, locale, t } from '../../lib/i18n'
  import { look } from '../../lib/kit'
  import { nameOf } from '../../lib/programs'
  import { d, scale } from '../../lib/look/scale.svelte'
  import { session } from '../../lib/session.svelte'
  import { theme } from '../../lib/look/theme.svelte'
  import { onKey } from '../../lib/windows/shortcuts.svelte'
  import { server } from '../../lib/state.svelte'
  import { icons, type IconName } from '../../ui/icons'
  import { close, focus, open, wm, type Win } from '../../lib/windows/wm.svelte'
  let { win, id }: { win: Win; id: string } = $props()
  let frame = $state<HTMLIFrameElement>()
  let url = $state('')
  let error = $state('')
  let ready = false
  const program = $derived(server.programs.find((p) => p.id === id))
  const code = $derived(language === 'wingdings' ? 'en-GB' : language)

  $effect(() => {
    post<{ url: string }>(`/programs/${q(id)}/open`).then((r) => (url = r.url), (e) => (error = e.message))
  })
  const say = (m: object) => frame?.contentWindow?.postMessage({ stevedore95: 1, ...m }, '*') // its origin has no name

  let saved: Promise<Record<string, unknown>> | undefined
  const values = () => (saved ??= get<Record<string, unknown>>(`/programs/${q(id)}/saved`))
  let writing = Promise.resolve<unknown>(undefined)

  const calls: Record<string, (...a: any[]) => unknown> = {
    hello: () => {
      ready = true
      say({ look: look(scale, code, theme.css) })
      return { id, name: program ? nameOf(program) : id, version: program?.version, language: code, locale: locale ?? languages[code]?.locale, user: session.user?.name, admin: session.user?.role !== 'user' }
    },
    title: (text) => void (win.title = String(text).slice(0, 200)),
    icon: (name) => void (Object.hasOwn(icons, name) && ((win.icon = name as IconName), (win.image = undefined))),
    // The size of the page, without the window around it.
    resize: (w, h) => {
      if (!(w > 0 && h > 0) || !frame) return
      const el = frame.closest<HTMLElement>('.window')!
      win.w = Math.min(wm.area.w, Math.max(d(120), d(w) + el.offsetWidth - frame.offsetWidth))
      win.h = Math.min(wm.area.h, Math.max(d(60), d(h) + el.offsetHeight - frame.offsetHeight))
      win.max = false
    },
    close: () => void close(win),
    alert: (text, title) => alert(String(text), title ? String(title) : win.title),
    confirm: (text, title) => confirm(String(text), title ? String(title) : win.title),
    prompt: (text, value, title) => prompt(String(text), title ? String(title) : win.title, String(value ?? '')),
    open: (address) => {
      if (String(address).startsWith('/')) open('explorer', { path: address }, { title: address, icon: 'folder' })
      else if (/^https?:\/\//.test(address)) window.open(address, '_blank', 'noopener')
      else throw new Error('open() needs a web address or a full path')
    },
    load: async (key) => (key === undefined ? await values() : ((await values())[key] ?? null)),
    save: async (key, value) => {
      const all = await values()
      if (value === null) delete all[key]
      else all[key] = value
      await (writing = writing.catch(() => {}).then(() => put(`/programs/${q(id)}/saved`, all)))
    },
    focus: () => wm.active !== win.id && focus(win),
    key: (k) => onKey(new KeyboardEvent('keydown', k)),
  }
  async function hear(e: MessageEvent) {
    const m = e.data
    if (!frame || e.source !== frame.contentWindow || m?.stevedore95 !== 1) return
    if (m.answer !== undefined) return void (m.answer === asked && answer?.(m.ok !== false))
    if (!Object.hasOwn(calls, m.call)) return m.id && say({ reply: m.id, error: `unknown call ${m.call}` })
    try {
      const value = await calls[m.call]!(...(m.args ?? []))
      if (m.id) say({ reply: m.id, value })
    } catch (x) {
      if (m.id) say({ reply: m.id, error: (x as Error).message })
    }
  }
  let asked = 0
  let answer: ((ok: boolean) => void) | undefined
  $effect(() => {
    win.beforeClose = () => {
      if (!ready) return true
      const id = ++asked
      return new Promise<boolean>((done) => {
        answer = done
        say({ ask: 'close', id })
        // A page that hangs must not keep its window. One that asks the user something may take longer.
        setTimeout(() => id === asked && !dialogOpen() && done(true), 1500)
      })
    }
  })
  const dialogOpen = () => !!document.querySelector('[role=alertdialog], .dialog')
  $effect(() => {
    void [scale.k, scale.em, theme.stamp]
    if (ready) say({ look: look(scale, code, theme.css) })
  })
  $effect(() => {
    if (wm.active === win.id && url) frame?.focus()
  })
  // A click into the frame isn't seen here; the browser only says that the focus went there.
  const blurred = () => setTimeout(() => document.activeElement === frame && wm.active !== win.id && focus(win))
</script>

<svelte:window onmessage={hear} onblur={blurred} />
{#if url}
  <!-- The server also sends these limits with every page. -->
  <iframe bind:this={frame} src={url} title={win.title} sandbox="allow-scripts allow-forms allow-modals allow-popups allow-popups-to-escape-sandbox allow-downloads allow-pointer-lock" allow="fullscreen; clipboard-write"></iframe>
{:else if error}<div class="body">{t`This program couldn't be opened: ${error}`}</div>{/if}

<style>
  iframe { flex: 1; min-height: 0; width: 100%; border: 0; background: var(--face); }
</style>
