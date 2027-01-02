<script lang="ts">
  // Preview: pictures, videos, audio and PDFs, with the rest of the folder one click away.
  import { t } from '../../lib/i18n'
  import { tick } from 'svelte'
  import { download, post } from '../../lib/api'
  import { showError } from '../../lib/dialogs.svelte'
  import { basename } from '../../lib/format'
  import { kindOf } from '../../lib/media'
  import Icon from '../../ui/Icon.svelte'
  import Step from '../../ui/Step.svelte'
  import AudioPlayer from './AudioPlayer.svelte'
  import { scale } from '../../lib/look/scale.svelte'
  import { wm, type Win } from '../../lib/windows/wm.svelte'
  /** files are the other paths to step through, in order. */
  let { win, path: first, files = [], time = 0 }: { win: Win; path: string; files?: string[]; /** Where a video or song was. */ time?: number } = $props()

  // svelte-ignore state_referenced_locally
  let path = $state(first)
  const at = $derived(files.indexOf(path))
  let found = $state('') // the type of a file whose name doesn't tell
  const kind = $derived(kindOf(path) || (found === 'application/pdf' ? 'pdf' : (found.split('/')[0] as ReturnType<typeof kindOf>)))
  const name = $derived(basename(path))
  /** What the server gave for a path. It counts only while that is the one to show: a player must not get a picture. */
  let got = $state.raw({ path: '', url: '' })
  const url = $derived(got.path === path ? got.url : '')
  let error = $state('')
  let resume = $state(0) // seconds, after a video or song lost its connection
  let retry: ReturnType<typeof setTimeout> | undefined

  let zoom = $state(0) // 0 fits the window
  let natural = $state<{ w: number; h: number } | null>(null)
  let boxW = $state(0)
  let boxH = $state(0)
  let box = $state<HTMLElement>()
  let pdfScale = $state(1)
  let page = $state(1)
  let pages = $state(0)
  const shown = $derived(kind === 'pdf' ? pdfScale : zoom || (natural ? Math.min(1, boxW / natural.w, boxH / natural.h) : 1))

  $effect(() => {
    win.title = t`${name} - Preview`
    win.icon = kind === 'video' ? 'film' : kind === 'audio' ? 'sound' : kind === 'pdf' ? 'pdf' : 'picture'
  })
  const link = async (p: string) => {
    const r = await post<{ url: string; type: string }>('/media', { path: p })
    if (p === path) found = r.type
    return r.url
  }
  let began = false
  // svelte-ignore state_referenced_locally
  win.keep = () => ({ path, files, time: root?.querySelector<HTMLMediaElement>('video, audio')?.currentTime || undefined })
  $effect(() => {
    const p = path
    got = { path: '', url: '' }
    error = ''
    natural = null
    zoom = pages = 0
    resume = began ? 0 : time
    began = true
    link(p).then((u) => p === path && (got = { path: p, url: u }), (e) => p === path && (error = e.message))
    return () => clearTimeout(retry)
  })
  /** Links end when the server restarts. A new, different one means that was all. */
  async function broken(e: Event) {
    const v = e.currentTarget as HTMLMediaElement | HTMLImageElement, p = path, old = url
    if (!v.isConnected || v.getAttribute('src') !== old) return // of the file before
    if (v instanceof HTMLMediaElement) resume = v.currentTime
    try {
      const u = await link(p)
      if (p !== path) return
      if (u !== old) got = { path: p, url: u }
      else error = kind === 'video' || kind === 'audio' ? (kind === 'video' ? t`Your browser can't play this video. Another program on your computer may.` : t`Your browser can't play this sound. Another program on your computer may.`) : t`This picture can't be shown.`
    } catch (err) {
      if (p !== path) return
      if ((err as { status?: number }).status === 0) retry = setTimeout(() => broken({ currentTarget: v } as unknown as Event), 3000)
      else error = (err as Error).message
    }
  }
  function loaded(e: Event) {
    const i = e.currentTarget as HTMLImageElement
    natural = { w: i.naturalWidth || 300, h: i.naturalHeight || 300 } // an SVG may have no size
  }
  function started(e: Event) {
    const v = e.currentTarget as HTMLVideoElement
    if (resume) v.currentTime = resume
    natural = v.videoWidth ? { w: v.videoWidth, h: v.videoHeight } : null
  }

  const more = $derived(at >= 0 && at < files.length - 1)
  let width = $state(0)
  const sides = $derived(kind !== 'audio' || width > 500) // they would cover the player
  const step = (back: boolean) => {
    const to = files[at + (back ? -1 : 1)]
    if (at >= 0 && to) path = to
  }
  // svelte-ignore state_referenced_locally
  Object.assign(win, { nav: step, keep: () => ({ path, files }) })
  async function setZoom(z: number) {
    const b = box, x = b ? (b.scrollLeft + b.clientWidth / 2) / b.scrollWidth : 0, y = b ? (b.scrollTop + b.clientHeight / 2) / b.scrollHeight : 0
    zoom = z && Math.max(0.1, Math.min(8, z))
    await tick()
    if (b && kind === 'image') b.scrollTo(x * b.scrollWidth - b.clientWidth / 2, y * b.scrollHeight - b.clientHeight / 2)
  }
  /** At the end of a song: on to the next one, past pictures and such. */
  function nextSong() {
    const to = at < 0 ? undefined : files.slice(at + 1).find((f) => kindOf(f) === 'audio')
    if (to) path = to
  }
  let player = $state<AudioPlayer>()
  const canZoom = $derived(!error && kind !== 'video' && kind !== 'audio')

  function key(e: KeyboardEvent) {
    if (e.ctrlKey || e.altKey || e.metaKey) return
    const el = e.target as HTMLElement
    const video = el.tagName === 'VIDEO' || (el as HTMLInputElement).type === 'range' // these have a use for the arrow keys
    if (!video && e.key === 'ArrowLeft') step(true)
    else if (!video && e.key === 'ArrowRight') step(false)
    else if (player && e.key === ' ' && el.tagName !== 'BUTTON' && (el as HTMLInputElement).type !== 'checkbox') player.toggle()
    else if (canZoom && (e.key === '+' || e.key === '=')) setZoom(shown * 1.25)
    else if (canZoom && e.key === '-') setZoom(shown / 1.25)
    else if (canZoom && e.key === '0') setZoom(0)
    else if (canZoom && e.key === '1') setZoom(1)
    else return
    e.preventDefault()
  }
  function wheel(e: WheelEvent) {
    if (!canZoom || !(e.ctrlKey || e.metaKey)) return
    e.preventDefault()
    setZoom(shown * Math.exp(-Math.max(-60, Math.min(60, e.deltaY)) / 250))
  }
  /** Dragging moves a zoomed picture around. */
  function pan(e: PointerEvent) {
    const b = box
    if (!b || e.button !== 0 || e.pointerType !== 'mouse' || (b.scrollWidth <= b.clientWidth && b.scrollHeight <= b.clientHeight)) return
    const x = b.scrollLeft + e.clientX / scale.z, y = b.scrollTop + e.clientY / scale.z
    const move = (m: PointerEvent) => b.scrollTo(x - m.clientX / scale.z, y - m.clientY / scale.z)
    const stop = () => {
      b.removeEventListener('pointermove', move)
      b.removeEventListener('pointerup', stop)
      b.removeEventListener('pointercancel', stop)
    }
    b.setPointerCapture(e.pointerId)
    b.addEventListener('pointermove', move)
    b.addEventListener('pointerup', stop)
    b.addEventListener('pointercancel', stop)
  }
  let root = $state<HTMLElement>()
  // Keep the keys working: what had the focus may be in another window, or a button that is now disabled or gone.
  $effect(() => {
    void [path, error, url]
    if (wm.active !== win.id) return
    tick().then(() => {
      const f = document.activeElement
      if (wm.active === win.id && (!f || !root?.contains(f) || f.matches(':disabled')) && !f?.closest('.dialog, .menu')) root?.focus({ preventScroll: true })
    })
  })
</script>

<!-- svelte-ignore a11y_no_noninteractive_tabindex, a11y_no_noninteractive_element_interactions -->
<div class="viewer" bind:this={root} bind:clientWidth={width} tabindex="0" role="group" aria-label={t`Preview`} onkeydown={key} onwheel={wheel}>
  <div class="toolbar">
    <Step back={at > 0} forward={more} go={step} labels={[t`Previous`, t`Next`]} />
    <div class="sep"></div>
    <button class="tool" disabled={!canZoom} onclick={() => setZoom(shown / 1.25)}>{t`Zoom out`}</button>
    <button class="tool" disabled={!canZoom} onclick={() => setZoom(shown * 1.25)}>{t`Zoom in`}</button>
    <button class={['tool', { on: canZoom && !zoom }]} disabled={!canZoom} onclick={() => setZoom(0)}>{t`Fit`}</button>
    <button class={['tool', { on: canZoom && zoom === 1 }]} disabled={!canZoom} onclick={() => setZoom(1)}>{t`Full size`}</button>
    <div class="sep"></div>
    <button class="tool" onclick={() => download(path).catch(showError)}>{t`Download`}</button>
  </div>
  <div class="sunken stage">
    {#if error}
      <div class="sorry panel"><p>{name}<br /><br />{error}</p><button onclick={() => download(path).catch(showError)}>{t`Download`}</button></div>
    {:else if !url}<p class="wait">{t`Loading...`}</p>
    {:else if kind === 'pdf'}
      {#await import('./Pdf.svelte')}<p class="wait">{t`Loading...`}</p>
      {:then m}{#key url}<m.default {url} {name} {zoom} bind:shown={pdfScale} bind:page bind:pages onerror={(e) => (error = e.message === t`This PDF needs a password.` ? e.message : t`This PDF is damaged or can't be read.`)} />{/key}
      {:catch}<p class="wait">{t`The PDF viewer couldn't be loaded. Refresh the page and try again.`}</p>{/await}
    {:else if kind === 'video'}
      <!-- svelte-ignore a11y_media_has_caption, a11y_autoplay -->
      <div class="screen"><video src={url} controls autoplay playsinline onloadedmetadata={started} onerror={broken}></video></div>
    {:else if kind === 'audio'}{#key url}<AudioPlayer bind:this={player} {url} {name} from={resume} onerror={broken} onended={nextSong} />{/key}
    {:else}
      <!-- svelte-ignore a11y_no_static_element_interactions -->
      <div class="scroll" bind:this={box} bind:offsetWidth={boxW} bind:offsetHeight={boxH} onpointerdown={pan} ondblclick={() => setZoom(zoom ? 0 : 1)}>
        <img src={url} alt={name} draggable="false" class={{ big: shown >= 3 }} style:width={natural ? `${natural.w * shown}px` : null} style:height={natural ? `${natural.h * shown}px` : null} style:visibility={natural ? null : 'hidden'}
          onload={loaded} onerror={broken} />
      </div>
    {/if}
    {#if at > 0 && sides}<button class="turn" title={t`Previous`} aria-label={t`Previous`} onclick={() => step(true)}><Icon name="back" /></button>{/if}
    {#if more && sides}<button class={['turn next', { bar: kind === 'pdf' || zoom }]} title={t`Next`} aria-label={t`Next`} onclick={() => step(false)}><Icon name="forward" /></button>{/if}
  </div>
  <div class="status">
    <span class="grow">{path}</span>
    {#if kind === 'pdf' && pages}<span>{t`Page ${page} of ${pages}`}</span>{:else if natural}<span>{natural.w} x {natural.h}</span>{/if}
    {#if canZoom}<span>{Math.round(shown * 100)}%</span>{/if}
    {#if at >= 0 && files.length > 1}<span>{t`${at + 1} of ${files.length}`}</span>{/if}
  </div>
</div>

<style>
  .viewer { flex: 1; min-height: 0; display: flex; flex-direction: column; outline: 0; }
  .toolbar { flex-wrap: wrap; }
  .stage { flex: 1; min-height: 0; position: relative; background: #808080; display: grid; }
  .scroll { position: absolute; inset: 2px; overflow: auto; display: flex; }
  img { margin: auto; flex: none; } .big { image-rendering: pixelated; }
  /* The frame is the wrapper's, so that nothing of it is left when the video fills the screen. */
  .screen { position: absolute; inset: 2px; background: #000; }
  video { display: block; width: 100%; height: 100%; background: #000; outline: 0; }
  video:fullscreen { position: fixed; inset: 0; width: 100%; height: 100%; max-width: none; max-height: none; margin: 0; padding: 0; border: 0; box-shadow: none; object-fit: contain; }
  video::backdrop { background: #000; }
  .wait { margin: auto; color: #fff; }
  .sorry { margin: auto; padding: 14px 18px; max-width: 90%; text-align: center; overflow-wrap: anywhere; background: var(--face); box-shadow: var(--window); }
  /* The arrows at the sides come with the mouse and stay on touch screens. */
  .turn { position: absolute; left: 8px; top: calc(50% - 24px); min-width: 0; width: 28px; height: 48px; padding: 0 !important; display: grid; place-items: center; opacity: 0; } .turn.next { left: auto; right: 8px; } .turn.next.bar { right: 24px; }
  .stage:hover .turn, .turn:focus-visible, :global(.touch) .turn { opacity: .85; } .turn:hover { opacity: 1 !important; }
  .status .grow { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
</style>
