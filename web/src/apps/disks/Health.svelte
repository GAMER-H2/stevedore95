<script lang="ts">
  import { t, tr } from '../../lib/i18n'
  import { get, q } from '../../lib/api'
  import { duration } from '../../lib/format'
  import type { Health } from '../../lib/types'
  import type { Win } from '../../lib/windows/wm.svelte'
  import Icon from '../../ui/Icon.svelte'
  let { device }: { win: Win; device: string } = $props()
  let h = $state<Health | null>(null)
  let error = $state('')
  $effect(() => void get<Health>('/disks/health?device=' + q(device)).then((r) => (h = r), (e) => (error = e.message)))
</script>

<div class="body">
  {#if error}<p>{error}</p>{:else if !h}<p>{t`Asking the disk...`}</p>
  {:else}
    <div class="row" style="gap: 12px; margin-bottom: 14px"><Icon size={32} name={h.verdict === 'unknown' ? 'question' : h.verdict === 'ok' ? 'info' : h.verdict === 'fail' ? 'error' : 'warning'} />
      <b>{tr(h.reason)}</b></div>
    <div class="form">
      <span>{t`Temperature:`}</span><span>{h.temp ? `${h.temp}°C` : t`unknown`}</span>
      <span>{t`Powered on:`}</span><span>{h.hours ? duration(h.hours * 3600) : t`unknown`}</span>
      {#if h.nvme}<span>{t`Rated life used:`}</span><span>{h.worn}%</span><span>{t`Errors:`}</span><span>{h.errors}</span>
      {:else}<span>{t`Replaced sectors:`}</span><span>{h.reallocated}</span><span>{t`Unreadable sectors:`}</span><span>{h.pending}</span>{/if}
    </div>
    {#if h.message}<p class="muted" style="margin-top: 12px">{h.message}</p>{/if}
  {/if}
</div>
