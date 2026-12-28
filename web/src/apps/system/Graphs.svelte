<script lang="ts">
  // What the server is doing, at the top of the Task Manager.
  import { t } from '../../lib/i18n'
  import { get } from '../../lib/api'
  import { bytes, duration, percent } from '../../lib/format'
  import { poll, server } from '../../lib/state.svelte'
  import type { Sample } from '../../lib/types'
  let history = $state<Sample[]>([])
  $effect(() => poll(async () => (history = await get<Sample[]>('/stats/history')), 2000))
  const s = $derived(server.stats)
  const N = 150
  /** Newest sample at the right edge. */
  const line = (pick: (s: Sample) => number, max: number) =>
    history.map((h, i) => `${((N - history.length + i) / (N - 1)) * 200},${50 - Math.min(1, max ? pick(h) / max : 0) * 49}`).join(' ')
  const netMax = $derived(Math.max(100_000, ...history.map((h) => Math.max(h.down, h.up))))
</script>

{#if s}
  <div class="graphs">
    <fieldset><legend>{t`CPU: ${Math.round(s.cpu)}%`}</legend>
      <svg viewBox="0 0 200 50" preserveAspectRatio="none" role="img" aria-label={t`CPU use over five minutes`}><polyline points={line((h) => h.cpu, 100)} /></svg></fieldset>
    <fieldset><legend>{t`Memory: ${percent(s.memUsed, s.memTotal)}%`}</legend>
      <svg viewBox="0 0 200 50" preserveAspectRatio="none" role="img" aria-label={t`Memory use over five minutes`}><polyline points={line((h) => h.memUsed, s.memTotal)} /></svg></fieldset>
    <fieldset class="net" title={t`Top of graph: ${bytes(netMax)}/s. The last five minutes are shown.`}><legend>{t`Network`} <span class="down">{bytes(s.down)}/s</span> <span class="up">{bytes(s.up)}/s</span></legend>
      <svg viewBox="0 0 200 50" preserveAspectRatio="none" role="img" aria-label={t`Network traffic over five minutes`}><polyline points={line((h) => h.down, netMax)} /><polyline class="y" points={line((h) => h.up, netMax)} /></svg></fieldset>
  </div>
  <div class="totals">
    {#each [
      [t`Memory`, t`${bytes(s.memUsed)} of ${bytes(s.memTotal)}`], [t`System disk`, t`${bytes(s.diskUsed)} of ${bytes(s.diskTotal)}`], [t`Temperature`, s.temp ? `${Math.round(s.temp)}°C` : t`no sensor`],
      [t`Swap`, s.swapTotal ? t`${bytes(s.swapUsed)} of ${bytes(s.swapTotal)}` : t`none`], [t`Up time`, duration(s.uptime)], [t`Load`, s.load.toFixed(2)],
    ] as [name, value] (name)}<div><span class="muted">{name}</span> <span>{value}</span></div>{/each}
  </div>
{/if}

<style>
  /* The caption with both speeds needs the most room. */
  .graphs { display: grid; grid-template-columns: minmax(0, 1fr) minmax(0, 1fr) minmax(0, 1.5fr); gap: 8px; flex: none; }
  fieldset { margin: 0; padding: 4px 8px 8px; min-width: 0; } legend { max-width: 100%; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  svg { display: block; width: 100%; height: 72px; box-shadow: var(--sunken); background: repeating-linear-gradient(#008000 0 1px, transparent 1px 12px), repeating-linear-gradient(90deg, #008000 0 1px, transparent 1px 12px), #000; }
  :global(.h700) svg { height: 48px; } :global(.h450) svg { height: 24px; }
  polyline { fill: none; stroke: #00ff00; stroke-width: 1.5; vector-effect: non-scaling-stroke; }
  .y { stroke: #ffff00; stroke-dasharray: 4 2; }
  .down::before, .up::before { content: ''; display: inline-block; border: 4px solid transparent; border-top-color: #00a000; border-bottom: 0; vertical-align: 1px; margin: 0 2px 0 4px; }
  .up::before { border-top: 0; border-bottom: 4px solid #b0a000; }
  .totals { display: grid; grid-template-columns: repeat(3, auto); justify-content: space-between; gap: 3px 12px; margin: 8px 4px; flex: none; }
  .totals div { min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  :global(.w480) .graphs { grid-template-columns: 1fr 1fr; } :global(.w480) .net { grid-column: 1 / 3; } :global(.w480) svg { height: 36px; }
  :global(.w480) .totals { grid-template-columns: repeat(2, auto); }
</style>
