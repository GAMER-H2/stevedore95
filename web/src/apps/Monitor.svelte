<script lang="ts">
  import { t } from '../lib/i18n'
  import { get } from '../lib/api'
  import { bytes, duration, percent } from '../lib/format'
  import { poll, server } from '../lib/state.svelte'
  import type { Sample } from '../lib/types'
  let history = $state<Sample[]>([])
  $effect(() => poll(async () => (history = await get<Sample[]>('/stats/history')), 2000))
  const s = $derived(server.stats)
  const N = 150
  /** Newest sample at the right edge, like Task Manager. */
  const line = (pick: (s: Sample) => number, max: number) =>
    history.map((h, i) => `${((N - history.length + i) / (N - 1)) * 200},${50 - Math.min(1, max ? pick(h) / max : 0) * 49}`).join(' ')
  const netMax = $derived(Math.max(100_000, ...history.map((h) => Math.max(h.down, h.up))))
</script>

<div class="body">
  {#if s}
    <div class="graphs">
      <fieldset><legend>{t`CPU: ${Math.round(s.cpu)}%`}</legend>
        <svg viewBox="0 0 200 50" preserveAspectRatio="none" role="img" aria-label="CPU use over five minutes"><polyline points={line((h) => h.cpu, 100)} /></svg></fieldset>
      <fieldset><legend>{t`Memory: ${percent(s.memUsed, s.memTotal)}%`}</legend>
        <svg viewBox="0 0 200 50" preserveAspectRatio="none" role="img" aria-label="Memory use over five minutes"><polyline points={line((h) => h.memUsed, s.memTotal)} /></svg></fieldset>
    </div>
    <fieldset><legend>{t`Network: down ${bytes(s.down)}/s (solid), up ${bytes(s.up)}/s (dashed)`}</legend>
      <svg viewBox="0 0 200 50" preserveAspectRatio="none" role="img" aria-label="Network traffic over five minutes"><polyline points={line((h) => h.down, netMax)} /><polyline class="y" points={line((h) => h.up, netMax)} /></svg>
      <div class="muted">{t`Top of graph: ${bytes(netMax)}/s. The last five minutes are shown.`}</div></fieldset>
    <fieldset><legend>{t`Totals`}</legend>
      <div class="totals">
        <span>{t`Memory`}</span><span>{t`${bytes(s.memUsed)} of ${bytes(s.memTotal)}`}</span>
        <span>{t`Swap`}</span><span>{s.swapTotal ? t`${bytes(s.swapUsed)} of ${bytes(s.swapTotal)}` : t`none`}</span>
        <span>{t`System disk`}</span><span>{t`${bytes(s.diskUsed)} of ${bytes(s.diskTotal)}`}</span>
        <span>{t`Load`}</span><span>{s.load.toFixed(2)}</span>
        <span>{t`Temperature`}</span><span>{s.temp ? `${Math.round(s.temp)}°C` : t`no sensor`}</span>
        <span>{t`Up time`}</span><span>{duration(s.uptime)}</span>
      </div></fieldset>
  {:else}{t`Reading...`}{/if}
</div>

<style>
  .graphs { display: grid; grid-template-columns: 1fr 1fr; gap: 10px; }
  svg { display: block; width: 100%; height: 80px; box-shadow: var(--sunken); background: repeating-linear-gradient(#008000 0 1px, transparent 1px 12px), repeating-linear-gradient(90deg, #008000 0 1px, transparent 1px 12px), #000; }
  polyline { fill: none; stroke: #00ff00; stroke-width: 1.5; vector-effect: non-scaling-stroke; }
  .y { stroke: #ffff00; stroke-dasharray: 4 2; }
  .totals { display: grid; grid-template-columns: max-content 1fr max-content 1fr; gap: 5px 12px; }
  :global(.w480) .totals { grid-template-columns: max-content 1fr; }
</style>
