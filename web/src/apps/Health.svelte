<script lang="ts">
  import { get, q } from '../lib/api'
  import { duration } from '../lib/format'
  import type { Health } from '../lib/types'
  import type { Win } from '../lib/wm.svelte'
  import Icon from '../ui/Icon.svelte'
  let { device }: { win: Win; device: string } = $props()
  let h = $state<Health | null>(null)
  let error = $state('')
  $effect(() => void get<Health>('/disks/health?device=' + q(device)).then((r) => (h = r), (e) => (error = e.message)))
  const worry = $derived(!!h && (h.passed === false || h.reallocated > 0 || h.pending > 0))
</script>

<div class="body">
  {#if error}<p>{error}</p>{:else if !h}<p>Asking the disk...</p>
  {:else}
    <div class="row" style="gap: 12px; margin-bottom: 14px"><Icon size={32} name={h.passed === null ? 'question' : worry ? 'warning' : 'info'} />
      <b>{h.passed === null ? 'This disk gives no verdict on its health.' : h.passed === false ? 'This disk says it is failing. Copy your files off it now.' : worry ? 'The disk passes its own check, but has damaged sectors. Keep a backup.' : 'This disk is healthy.'}</b></div>
    <div class="form">
      <span>Temperature:</span><span>{h.temp ? `${h.temp}°C` : 'unknown'}</span>
      <span>Powered on:</span><span>{h.hours ? duration(h.hours * 3600) : 'unknown'}</span>
      <span>Replaced sectors:</span><span>{h.reallocated}</span>
      <span>Unreadable sectors:</span><span>{h.pending}</span>
    </div>
    {#if h.message}<p class="muted" style="margin-top: 12px">{h.message}</p>{/if}
  {/if}
</div>
