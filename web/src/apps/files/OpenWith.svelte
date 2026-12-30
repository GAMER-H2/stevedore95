<script lang="ts">
  // Chooses the program for a file, once or for all of its kind.
  import { t } from '../../lib/i18n'
  import { download } from '../../lib/api'
  import { showError } from '../../lib/dialogs.svelte'
  import { join } from '../../lib/format'
  import { endingOf, usual } from '../../lib/kinds'
  import { openers } from '../../lib/opening'
  import { saveSettings, server } from '../../lib/state.svelte'
  import type { FileEntry } from '../../lib/types'
  import { close, type Win } from '../../lib/windows/wm.svelte'
  import AppIcon from '../../ui/AppIcon.svelte'
  import Icon from '../../ui/Icon.svelte'
  let { win, dir, e, others }: { win: Win; dir: string; e: FileEntry; others: FileEntry[] } = $props()

  const ending = $derived(endingOf(e.name))
  const list = $derived(openers(dir, e, others))
  // svelte-ignore state_referenced_locally
  let chosen = $state((server.settings?.openWith[ending] ?? usual(e.name)) || 'notepad')
  let always = $state(false)

  async function ok() {
    const o = list.find((x) => x.id === chosen)
    if (!o) return
    void close(win)
    if (always && ending) {
      const { [ending]: _, ...rest } = server.settings!.openWith
      await saveSettings({ ...server.settings!, openWith: chosen === usual(e.name) ? rest : { ...rest, [ending]: chosen } }).catch(showError)
    }
    await o.open()
  }
  function fetch() {
    void close(win)
    download(join(dir, e.name)).catch(showError)
  }
</script>

<form class="body col" onsubmit={(ev) => (ev.preventDefault(), ok())}>
  <p class="what">{t`Choose the program to open ${e.name} with.`}</p>
  <div class="sunken grow list" role="radiogroup" aria-label={t`Open With`}>
    {#each list as o (o.id)}
      <label class={{ sel: chosen === o.id }} ondblclick={ok}><input type="radio" name="o{win.id}" value={o.id} bind:group={chosen} /><span class="pic">{#if o.image}<AppIcon src={o.image} size={16} />{:else}<Icon name={o.icon} />{/if}</span>{o.label}</label>
    {/each}
  </div>
  {#if ending}<label class="check"><input type="checkbox" bind:checked={always} />{t`Always use this program for .${ending} files`}</label>{/if}
  <div class="row"><button type="button" onclick={fetch}>{t`Download`}</button><span class="grow"></span><button class="default" disabled={!list.some((x) => x.id === chosen)}>{t`OK`}</button><button type="button" onclick={() => close(win)}>{t`Cancel`}</button></div>
</form>

<style>
  .body { gap: 8px; } .what { overflow-wrap: anywhere; }
  .list { padding: 2px; overflow: auto; }
  .list label { display: flex; align-items: center; gap: 6px; padding: 3px 5px; }
  .list input { position: absolute; opacity: 0; pointer-events: none; }
  .list .sel { background: var(--select); color: var(--select-text); }
  .pic { width: 16px; height: 16px; line-height: 0; }
</style>
