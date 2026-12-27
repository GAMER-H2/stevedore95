<script lang="ts">
  import type { Task } from '../lib/jobs.svelte'
  import { post } from '../lib/api'
  import { confirm, showError } from '../lib/dialogs.svelte'
  import { close, type Win } from '../lib/wm.svelte'
  import Icon from '../ui/Icon.svelte'
  let { win, task }: { win: Win; task: Task } = $props()
  async function stop() {
    if (await confirm(`Stop this?\n\n${task.title}`, 'Stop', 'Stop', 'warning')) await post(`/jobs/${task.id}/stop`).catch(showError)
  }
  let pre = $state<HTMLElement>()
  let stick = true
  $effect(() => {
    void task.log
    if (stick && pre) pre.scrollTop = pre.scrollHeight
  })
</script>

<div class="body col">
  <div class="row head">
    <Icon size={32} name={task.status === 'failed' ? 'error' : task.status === 'done' ? 'info' : 'settings'} />
    <div class="grow selectable">
      {#if task.status === 'running'}{task.title}...
      {:else if task.status === 'done'}{task.title}: finished.
      {:else}{task.title}: failed.<br />{task.error}{/if}
    </div>
  </div>
  <div class="bar" role="progressbar" aria-label={task.title}>
    {#if task.status === 'running' && task.progress === null}<i class="busy"></i>
    {:else}<i style:width="{task.status === 'done' ? 100 : (task.progress ?? 0)}%"></i>{/if}
  </div>
  <pre class="sunken grow selectable" bind:this={pre} onscroll={() => (stick = !!pre && pre.scrollHeight - pre.scrollTop - pre.clientHeight < 30)}>{task.log}</pre>
  <div class="row end">
    {#if task.status === 'running'}<span class="grow muted">You can close this window; the work carries on.</span>{#if task.canStop}<button onclick={stop}>Stop</button>{/if}{/if}
    <button class="default" onclick={() => close(win)}>{task.status === 'running' ? 'Hide' : 'Close'}</button>
  </div>
</div>

<style>
  .body { gap: 8px; } .head { gap: 12px; min-height: 34px; overflow-wrap: anywhere; }
  pre { margin: 0; padding: 5px; overflow: auto; font: 12px/1.35 'Courier New', monospace; white-space: pre-wrap; overflow-wrap: anywhere; }
  .busy { width: 30%; animation: slide 1.6s steps(20) infinite alternate; }
  @keyframes slide { to { transform: translateX(233%); } }
</style>
