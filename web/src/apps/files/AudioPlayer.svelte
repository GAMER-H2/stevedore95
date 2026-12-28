<script lang="ts">
  // Preview's music player, after the Windows 95 CD Player.
  import { t } from '../../lib/i18n'
  let { url, name, from, paused = $bindable(true), onerror, onended }: { url: string; name: string; from: number; paused?: boolean; onerror: (e: Event) => void; onended: () => void } = $props()

  const store = (k: string, or: number) => Number(localStorage.getItem(k) ?? or)
  let el = $state<HTMLAudioElement>()
  let time = $state(0)
  let duration = $state(0)
  let volume = $state(store('s95-volume', 1))
  let next = $state(!!store('s95-play-next', 1))
  $effect(() => localStorage.setItem('s95-volume', String(volume)))
  $effect(() => localStorage.setItem('s95-play-next', next ? '1' : '0'))

  const long = $derived(Number.isFinite(duration) ? duration : 0)
  const show = (s: number) => {
    const n = Math.floor(s), h = Math.floor(n / 3600), mm = String(Math.floor(n / 60) % 60).padStart(2, '0'), ss = String(n % 60).padStart(2, '0')
    return h ? `${h}:${mm}:${ss}` : `${mm}:${ss}`
  }
  const seek = (to: number) => el && (el.currentTime = Math.max(0, Math.min(long || to, to)))
  export const toggle = () => void (paused ? el?.play().catch(() => {}) : el?.pause())
  function stop() {
    el?.pause()
    seek(0)
  }
</script>

<div class="player">
  <!-- svelte-ignore a11y_autoplay -->
  <audio bind:this={el} src={url} autoplay bind:paused bind:currentTime={time} bind:duration bind:volume onloadedmetadata={() => from && seek(from)} {onerror} onended={() => next && onended()}></audio>
  <div class="case panel">
    <div class="lcd" aria-hidden="true"><span class="dim8">{long >= 3600 ? '8:88:88' : '88:88'}</span><span class="time">{show(time)}</span><span class="state">{paused ? (time ? t`Paused` : t`Stopped`) : t`Playing`}</span></div>
    <div class="track" title={name}>{name}</div>
    <div class="row"><input type="range" class="grow" aria-label={t`Position`} min="0" max={long || 1} step="any" disabled={!long} bind:value={() => time, seek} aria-valuetext={show(time)} /><span class="long">{long ? show(long) : '--:--'}</span></div>
    <div class="row keys">
      <button aria-label={paused ? t`Play` : t`Pause`} title={`${paused ? t`Play` : t`Pause`} (${t`Space`})`} class="wide" onclick={toggle}><svg class="px" width="12" height="12"><path d={paused ? 'M2 0l9 6-9 6z' : 'M1 0h4v12H1zM7 0h4v12H7z'} /></svg></button>
      <button aria-label={t`Stop`} title={t`Stop`} onclick={stop}><svg class="px" width="12" height="12"><path d="M1 1h10v10H1z" /></svg></button>
      <button aria-label={t`Back 10 seconds`} title={t`Back 10 seconds`} onclick={() => seek(time - 10)}><svg class="px" width="12" height="12"><path d="M6 0v12L0 6zM12 0v12L6 6z" /></svg></button>
      <button aria-label={t`Forward 10 seconds`} title={t`Forward 10 seconds`} onclick={() => seek(time + 10)}><svg class="px" width="12" height="12"><path d="M0 0l6 6-6 6zM6 0l6 6-6 6z" /></svg></button>
      <span class="grow"></span>
      <label class="row">{t`Volume:`} <input type="range" class="vol" min="0" max="1" step="0.01" bind:value={volume} /></label>
    </div>
    <label class="check"><input type="checkbox" bind:checked={next} />{t`Play the next audio file in this folder afterwards`}</label>
  </div>
</div>

<style>
  .player { position: absolute; inset: 2px; display: flex; overflow: auto; padding: 8px; background: var(--face); }
  .case { margin: auto; width: min(400px, 100%); padding: 12px; display: flex; flex-direction: column; gap: 9px; }
  .lcd { position: relative; height: 62px; background: #000; box-shadow: var(--sunken); color: #80ff00; font: 700 44px/62px var(--mono), monospace; text-align: center; overflow: hidden; }
  .lcd > * { position: absolute; inset: 0; } .dim8 { opacity: .13; }
  .lcd .state { inset: auto 8px 5px auto; font: var(--font-size)/1 var(--ui), Arial, sans-serif; }
  .track { padding: 4px 6px; background: var(--field); color: var(--field-text); box-shadow: var(--sunken); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .keys button, .keys button:not(:disabled):active { min-width: 0; width: 30px; height: 26px; padding: 0; } .keys button.wide { width: 52px !important; }
  .vol { width: 90px; } .long { min-width: 34px; text-align: right; }
</style>
