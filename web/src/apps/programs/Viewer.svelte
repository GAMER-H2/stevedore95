<script lang="ts">
  // "Viewer": the graphical programs that run on the server. Their windows are ViewerWindow.svelte.
  import { t } from '../../lib/i18n'
  import { api, get } from '../../lib/api'
  import { confirm, showError } from '../../lib/dialogs.svelte'
  import { gui, install, run, winOf } from '../../lib/viewer/viewer.svelte'
  import { poll } from '../../lib/state.svelte'
  import { focus, type Win } from '../../lib/windows/wm.svelte'
  import Icon from '../../ui/Icon.svelte'
  let { win }: { win: Win } = $props()
  interface Running { id: number; name: string; pid: number; windows: string[]; started: string }
  let data = $state<{ installed: boolean; sound: boolean; display: string; programs: Running[] } | null>(null)
  let command = $state('')
  let busy = $state(false)
  const load = async () => void (data = await get('/viewer'))
  $effect(() => poll(load, 2000))

  async function start(e: SubmitEvent) {
    e.preventDefault()
    if (!command.trim() || busy) return
    busy = true
    if (await run('/viewer/run', { command }, command)) command = ''
    busy = false
    await load().catch(() => {})
  }
  async function end(p: Running) {
    if (!(await confirm(t`End ${p.name}? What isn't saved is lost.`, t`Viewer`, t`End`, 'warning'))) return
    await api('DELETE', `/viewer/${p.id}`).catch((e) => showError(e, p.name))
    await load().catch(() => {})
  }
  function show(p: Running) {
    const id = Object.keys(gui.views).find((i) => p.windows.includes(gui.views[+i]!.title) && winOf(+i))
    if (id) focus(winOf(+id)!)
  }
</script>

<div class="body col">
  <div class="row head"><Icon name="viewer" size={32} /><span class="grow">{t`Graphical programs on the server get a window on this desktop. Type the name of one here or in a terminal, and it appears by itself.`}</span></div>
  {#if data && !data.installed}
    <div class="row"><span class="grow">{t`The Viewer needs the packages xvfb and pulseaudio, which aren't installed yet.`}</span><button onclick={() => install().then(load, showError)}>{t`Install`}</button></div>
  {:else}
    <form class="row" onsubmit={start}><label for="g{win.id}">{t`Open:`}</label><input id="g{win.id}" class="grow readable" type="text" bind:value={command} disabled={busy} autocomplete="off" autocapitalize="off" spellcheck="false" placeholder="xterm" /><button class="default" disabled={busy || !command.trim()}>{t`Run`}</button></form>
    {#if data && !data.sound}<div class="row"><span class="grow">{t`Programs are silent because the package pulseaudio isn't installed.`}</span><button onclick={() => install(true).then(load, showError)}>{t`Install`}</button></div>{/if}
  {/if}
  <div class="sunken grow list">
    <table class="list"><thead><tr><th>{t`Program`}</th><th>{t`#viewer Windows`}</th><th>{t`Process`}</th><th></th></tr></thead><tbody>
      {#each data?.programs ?? [] as p (p.id)}
        <tr ondblclick={() => show(p)}><td>{p.name}</td><td class="wide">{p.windows.join(', ')}</td><td>{p.pid}</td><td><button onclick={() => end(p)}>{t`End`}</button></td></tr>
      {:else}<tr><td colspan="4" class="muted">{data ? t`No graphical programs are open.` : t`Loading...`}</td></tr>{/each}
    </tbody></table>
  </div>
</div>

<style>
  .body { gap: 9px; } .head { gap: 12px; align-items: flex-start; }
  .list { overflow: auto; } td.wide { max-width: 200px; overflow: hidden; text-overflow: ellipsis; }
</style>
