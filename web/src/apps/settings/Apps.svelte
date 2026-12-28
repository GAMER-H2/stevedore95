<script lang="ts">
  // Settings > Apps: everything that was added to this server, its folders, and Docker.
  import { stackMenu } from '../../lib/actions'
  import { t } from '../../lib/i18n'
  import { imageOf, nameOf, programLog, removeProgram, startProgram } from '../../lib/programs'
  import { server } from '../../lib/state.svelte'
  import type { InstalledProgram, Settings } from '../../lib/types'
  import { openOnce } from '../../lib/windows/wm.svelte'
  import AppIcon from '../../ui/AppIcon.svelte'
  import Icon from '../../ui/Icon.svelte'
  import Docker from './Docker.svelte'
  import { showMenu } from '../../ui/menu.svelte'

  const states = { running: t`Running`, partial: t`Partly running`, stopped: t`Stopped`, down: t`Not started` }
  const programMenu = (p: InstalledProgram) => [
    { label: t`Open`, bold: true, run: () => startProgram(p) },
    null,
    { label: t`Update...`, run: () => openOnce('updater') },
    ...(p.service ? [{ label: t`View Log`, run: () => programLog(p) }] : []),
    null,
    { label: t`Remove...`, run: () => removeProgram(p) },
  ]
  let { form = $bindable(), id }: { form: Settings; id: number } = $props()
</script>

<div class="row" style="margin-bottom: 8px"><button onclick={() => openOnce('browser')}><Icon name="ie" />{t`Add new app...`}</button><button onclick={() => openOnce('installer')}><Icon name="installer" />{t`Add program...`}</button><span class="grow"></span><button onclick={() => openOnce('updater')}><Icon name="update" />{t`Open Updater`}</button></div>
<div class="sunken applist">
  <table class="list"><thead><tr><th>{t`App`}</th><th>{t`Status`}</th><th></th></tr></thead><tbody>
    {#each server.stacks as s (s.name)}
      <tr oncontextmenu={(e) => showMenu(e, stackMenu(s))}><td title={s.dir}><AppIcon src={s.icon} size={16} />&nbsp; {s.title}</td>
        <td>{states[s.state]}{s.update ? t`, update available` : ''}{s.managed ? '' : t` (file not readable)`}</td>
        <td style="text-align: right"><button class="mini" onclick={(e) => showMenu(e, stackMenu(s))}>{t`Actions`}</button></td></tr>
    {:else}<tr><td colspan="3">{t`No compose apps yet.`}</td></tr>{/each}
    {#each server.programs.filter((p) => !p.theme) as p (p.id)}
      <tr oncontextmenu={(e) => showMenu(e, programMenu(p))}><td title={p.source}><AppIcon src={imageOf(p)} size={16} />&nbsp; {nameOf(p)}</td>
        <td>{p.state && p.state !== 'running' ? t`Program ${p.version}, its service isn't running` : t`Program ${p.version}`}</td>
        <td style="text-align: right"><button class="mini" onclick={(e) => showMenu(e, programMenu(p))}>{t`Actions`}</button></td></tr>
    {/each}
  </tbody></table>
</div>
<fieldset data-section="windows"><legend>{t`Docker apps`}</legend>
  <label class="check"><input type="checkbox" bind:checked={form.appWindows} />{t`Open in windows on the desktop, not in new browser tabs`}</label>
  <p class="muted" style="margin: 2px 0 0 19px">{t`To choose for a single app, right-click it and open its Properties.`}</p></fieldset>
<fieldset><legend>{t`Folders`}</legend><div class="form">
  <label for="s{id}">{t`Apps:`}</label><input id="s{id}" type="text" bind:value={form.stacksDir} />
  <span class="help">{t`One folder per app, each with a compose file. Dockge uses /opt/stacks, so both can share it.`}</span>
  <label for="m{id}">{t`Media:`}</label><input id="m{id}" type="text" bind:value={form.mediaDir} />
  <span class="help">{t`Suggested to apps from the store. Set it to your merged drive, if you have one.`}</span></div></fieldset>
<fieldset data-section="agents"><legend>{t`Agents`}</legend><div class="form">
  <label for="l{id}">{t`Local models:`}</label><input id="l{id}" type="text" bind:value={form.modelServer} placeholder="http://gaming-pc:11434" spellcheck="false" />
  <span class="help">{t`The address of Ollama, or of another server that works like OpenAI's. Leave it empty to use Ollama on this server.`}</span></div></fieldset>
<div data-section="docker"><Docker /></div>

<style>
  .applist { flex: none; min-height: 80px; max-height: 260px; margin-bottom: 10px; overflow: auto; padding: 2px; }
</style>
