<script lang="ts">
  // The wallpaper and the screen saver effect on top of it. Also used, scaled down, as the preview in Settings.
  import { t } from '../lib/i18n'
  import { ApiError, post } from '../lib/api'
  import { isVideo } from '../lib/media'
  import { play } from '../lib/look/savers'
  import type { Settings } from '../lib/types'

  let { look, w, h, covered = false, preview = false }: { look: Settings; w: number; h: number; covered?: boolean; preview?: boolean } = $props()

  const name = $derived(look.wallpaper)
  const video = $derived(isVideo(name))
  let url = $state('')
  let ready = $state('')
  let failed = $state('')
  let tries = 0
  let again: ReturnType<typeof setTimeout> | undefined

  async function load(n: string) {
    clearTimeout(again)
    try {
      const r = await post<{ url: string }>('/media', { wallpaper: n })
      if (n === name) url = r.url
    } catch (e) {
      if (n !== name) return
      if (e instanceof ApiError && e.status >= 400 && e.status < 500) failed = t`File not found`
      else again = setTimeout(() => load(n), 5000) // the server is restarting
    }
  }
  $effect(() => {
    url = ready = failed = ''
    tries = 0
    if (name) load(name)
    return () => clearTimeout(again)
  })
  /** Links end when the server restarts, so a failure is worth another try with a new one. */
  function broken() {
    if (++tries > 2) return void (failed = t`This browser can't show it`)
    const n = name
    url = ''
    clearTimeout(again)
    again = setTimeout(() => load(n), 1500)
  }
  function loaded() {
    ready = url
    tries = 0
  }

  let hidden = $state(document.hidden)
  const paused = $derived(hidden || covered)
  const quiet = $derived(preview || !look.wallpaperSound)
  let player = $state<HTMLVideoElement>()
  $effect(() => {
    const v = player
    if (!v || !url) return
    if (paused) return v.pause()
    v.muted = quiet
    const unmute = () => {
      v.muted = quiet
      off()
    }
    const off = () => ['pointerdown', 'keydown'].forEach((t) => removeEventListener(t, unmute, true))
    v.play().catch((e) => {
      // Browsers only allow sound after a click or key press.
      if (e.name !== 'NotAllowedError' || v.muted) return
      v.muted = true
      v.play().catch(() => {})
      ;['pointerdown', 'keydown'].forEach((t) => addEventListener(t, unmute, true))
    })
    return off
  })

  // Derived, so that saving some other setting doesn't start the effect again.
  const saver = $derived(look.saver)
  const onIdle = $derived(look.saverWhen === 'idle')
  const minutes = $derived(look.saverMinutes)
  let idle = $state(false)
  $effect(() => {
    if (preview || saver === 'none' || !onIdle) return
    const wait = minutes * 60000
    let timer: ReturnType<typeof setTimeout>
    const busy = () => {
      idle = false
      clearTimeout(timer)
      timer = setTimeout(() => (idle = true), wait)
    }
    const events = ['pointermove', 'pointerdown', 'keydown', 'wheel']
    events.forEach((t) => addEventListener(t, busy, { capture: true, passive: true }))
    busy()
    return () => {
      clearTimeout(timer)
      events.forEach((t) => removeEventListener(t, busy, true))
    }
  })
  const saving = $derived(saver !== 'none' && (preview || !onIdle || idle))
  let canvas = $state<HTMLCanvasElement>()
  $effect(() => {
    if (canvas && saving && !paused) return play(canvas, saver, w, h)
  })
</script>

<svelte:document onvisibilitychange={() => (hidden = document.hidden)} />

<div class="bg fit-{look.wallpaperFit}">
  {#if name && url}
    {#if video}
      <video bind:this={player} src={url} loop playsinline muted={quiet} disablepictureinpicture onloadeddata={loaded} onerror={broken}></video>
    {:else}
      <img src={url} alt="" class="probe" onload={loaded} onerror={broken} />
      {#if ready}<div class="pic" style:background-image="url({ready})"></div>{/if}
    {/if}
  {/if}
  {#if saving}<canvas bind:this={canvas}></canvas>{/if}
  {#if preview && failed}<p style:font-size="{w / 14}px">{failed}</p>{/if}
</div>

<style>
  .bg, .pic, video, canvas { position: absolute; inset: 0; width: 100%; height: 100%; pointer-events: none; }
  .bg { overflow: hidden; }
  .probe { position: absolute; width: 1px; height: 1px; opacity: 0; }
  .pic { background: center no-repeat; }
  .fit-fill .pic { background-size: cover; } .fit-fit .pic { background-size: contain; } .fit-stretch .pic { background-size: 100% 100%; }
  .fit-tile .pic { background: 0 0 repeat; }
  .fit-fill video { object-fit: cover; } .fit-fit video { object-fit: contain; } .fit-stretch video { object-fit: fill; } .fit-tile video, .fit-centre video { object-fit: none; }
  p { position: absolute; inset: 0; margin: 0; display: grid; place-items: center; text-align: center; color: #fff; background: #000a; }
</style>
