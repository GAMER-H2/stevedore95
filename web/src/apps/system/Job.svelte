<script lang="ts">
  import { t } from '../../lib/i18n'
  import { newTask, resume, type Task } from '../../lib/jobs.svelte'
  import { post } from '../../lib/api'
  import { confirm, showError } from '../../lib/dialogs.svelte'
  import { close, type Win } from '../../lib/windows/wm.svelte'
  import Icon from '../../ui/Icon.svelte'
  let { win, task: given, job, brief }: { win: Win; task?: Task; /** One that goes on since the last time. */ job?: { id: string; title: string }; /** The window closes by itself. */ brief?: boolean } = $props()
  // svelte-ignore state_referenced_locally
  const task = given ?? newTask(job!.title, true)
  // svelte-ignore state_referenced_locally
  win.keep = () => (task.id ? { job: { id: task.id, title: task.title }, brief } : null)
  // svelte-ignore state_referenced_locally
  if (!given) resume(job!.id, task).then((known) => void ((!known || (brief && task.status === 'done')) && close(win)))
  async function stop() {
    if (await confirm(t`Stop this?\n\n${task.title}`, t`Stop`, t`Stop`, 'warning')) await post(`/jobs/${task.id}/stop`).catch(showError)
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
      {:else if task.status === 'done'}{t`${task.title}: finished.`}
      {:else}{t`${task.title}: failed.`}<br />{task.error}{/if}
    </div>
  </div>
  <div class="bar" role="progressbar" aria-label={task.title}>
    {#if task.status === 'running' && task.progress === null}<i class="busy"></i>
    {:else}<i style:width="{task.status === 'done' ? 100 : (task.progress ?? 0)}%"></i>{/if}
  </div>
  <pre class="sunken grow selectable" bind:this={pre} onscroll={() => (stick = !!pre && pre.scrollHeight - pre.scrollTop - pre.clientHeight < 30)}>{task.log}</pre>
  <div class="row end">
    {#if task.status === 'running'}<span class="grow muted">{t`You can close this window; the work carries on.`}</span>{#if task.canStop}<button onclick={stop}>{t`Stop`}</button>{/if}{/if}
    <button class="default" onclick={() => close(win)}>{task.status === 'running' ? t`Hide` : t`Close`}</button>
  </div>
</div>

<style>
  .body { gap: 8px; } .head { gap: 12px; min-height: 34px; overflow-wrap: anywhere; }
  pre { margin: 0; padding: 5px; overflow: auto; white-space: pre-wrap; overflow-wrap: anywhere; }
  .busy { width: 30%; animation: slide 1.6s steps(20) infinite alternate; }
  @keyframes slide { to { transform: translateX(233%); } }
</style>
