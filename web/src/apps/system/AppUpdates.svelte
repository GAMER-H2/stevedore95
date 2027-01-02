<script lang="ts">
  // The Docker apps that are being updated.
  import { t } from '../../lib/i18n'
  import { keepUpdates, resumeUpdates, updates, type AppUpdate, type KeptUpdate } from '../../lib/appUpdates.svelte'
  import { close, type Win } from '../../lib/windows/wm.svelte'
  import AppIcon from '../../ui/AppIcon.svelte'
  import Icon from '../../ui/Icon.svelte'
  let { win, apps }: { win: Win; /** From the last time. */ apps?: KeptUpdate[] } = $props()
  // svelte-ignore state_referenced_locally
  if (apps) resumeUpdates(apps)
  // svelte-ignore state_referenced_locally
  win.keep = keepUpdates
  const list = $derived(updates.list), of = (s: string) => list.filter((x) => x.task.status === s).length
  const total = $derived(list.length), failed = $derived(of('failed')), ended = $derived(total - of('running'))
  let picked = $state('')
  /** The one with its log below: the chosen one, or one with something to say. */
  const shown = $derived(list.find((x) => x.name === picked) ?? list.find((x) => x.task.status === 'failed') ?? list.find((x) => x.task.status === 'running' && x.task.log) ?? list.at(-1))
  const status = ({ task }: AppUpdate) => (task.status === 'done' ? t`Updated` : task.status === 'failed' ? t`Failed` : task.log ? t`Updating...` : t`Waiting`)
  $effect(() => void (win.title = ended < total ? t`Updating Apps (${ended} of ${total})` : t`Update Apps`))
  let pre = $state<HTMLElement>()
  $effect(() => {
    void shown?.task.log
    if (pre) pre.scrollTop = pre.scrollHeight
  })
</script>

<div class="body col">
  <div class="row head">
    <Icon size={32} name={ended < total ? 'update' : failed ? 'error' : 'info'} />
    <div class="grow">{ended < total ? t`Updating apps. Finished: ${ended} of ${total}.` : failed ? t`Finished. Apps that couldn't be updated: ${failed}.` : t`Finished. All apps were updated.`}</div>
  </div>
  <div class="bar" role="progressbar" aria-label={t`Update Apps`} aria-valuenow={ended} aria-valuemax={total}><i style:width="{(ended / (total || 1)) * 100}%"></i></div>
  <div class="sunken apps" role="listbox" aria-label={t`Apps`}>
    {#each list as x (x.name)}
      <button class={['item', { sel: x === shown }]} role="option" aria-selected={x === shown} onclick={() => (picked = x.name)}>
        <AppIcon src={x.icon} size={16} /><span class="grow">{x.title}</span>
        {#if x.task.status !== 'running'}<Icon name={x.task.status === 'done' ? 'updated' : 'error'} />{/if}<span class="state">{status(x)}</span>
      </button>
    {/each}
  </div>
  <pre class="sunken grow selectable" bind:this={pre}>{shown?.task.log}{shown?.task.error}</pre>
  <div class="row end">
    <span class="grow muted">{ended < total ? t`You can close this window; the work carries on.` : ''}</span>
    <button class="default" onclick={() => close(win)}>{ended < total ? t`Hide` : t`Close`}</button>
  </div>
</div>

<style>
  .body { gap: 8px; } .head { gap: 12px; min-height: 34px; }
  .apps { flex: 1.2 1 0; min-height: 80px; overflow: auto; padding: 2px; }
  .item { width: 100%; display: flex; align-items: center; gap: 6px; min-height: 22px; padding: 2px 6px; background: none; box-shadow: none; text-align: left; }
  .item.sel { background: var(--select); color: var(--select-text); }
  .item .grow { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; } .state { width: 82px; flex: none; }
  pre { flex: 1 1 0; min-height: 60px; margin: 0; padding: 5px; overflow: auto; white-space: pre-wrap; overflow-wrap: anywhere; }
</style>
