<script lang="ts">
  // Recycle Bin: what was deleted, to put back or delete for good.
  import { t } from '../../lib/i18n'
  import { forget, iconOf, restore } from '../../lib/files.svelte'
  import { basename, bytes, date, parent } from '../../lib/format'
  import { bin, loadBin } from '../../lib/recycle.svelte'
  import { server } from '../../lib/state.svelte'
  import { tapped } from '../../lib/touch'
  import type { FileEntry, Recycled } from '../../lib/types'
  import { band } from '../../lib/windows/drag.svelte'
  import Icon from '../../ui/Icon.svelte'
  import { showMenu } from '../../ui/menu.svelte'

  let selected = $state<string[]>([])
  let anchor = ''
  const chosen = $derived(bin.items.filter((x) => selected.includes(x.id)))
  const days = $derived(server.settings?.recycleDays ?? -1)
  loadBin()

  function click(e: MouseEvent, id: string) {
    const all = bin.items.map((x) => x.id)
    if (e.shiftKey && all.includes(anchor)) {
      const [a, b] = [all.indexOf(anchor), all.indexOf(id)].sort((x, y) => x - y)
      return void (selected = all.slice(a, b! + 1))
    }
    anchor = id
    // With a finger there is no Ctrl, so each tap adds one.
    if (e.ctrlKey || e.metaKey || tapped()) selected = selected.includes(id) ? selected.filter((x) => x !== id) : [...selected, id]
    else selected = [id]
  }
  function menu(e: MouseEvent, x: Recycled) {
    if (!selected.includes(x.id)) selected = [x.id]
    showMenu(e, [{ label: t`Restore`, bold: true, run: () => restore(chosen) }, null, { label: t`Delete`, run: () => forget(chosen) }])
  }
  function key(e: KeyboardEvent) {
    const k = e.key.toLowerCase()
    if ((e.ctrlKey || e.metaKey) && k === 'a') selected = bin.items.map((x) => x.id)
    else if (k === 'delete') void forget(chosen)
    else return
    e.preventDefault()
  }
</script>

<!-- svelte-ignore a11y_no_static_element_interactions -->
<div class="bin" onkeydown={key}>
  <div class="toolbar">
    <button class="tool" disabled={!chosen.length} onclick={() => restore(chosen)}>{t`Restore`}</button>
    <button class="tool" disabled={!chosen.length} onclick={() => forget(chosen)}>{t`Delete`}</button>
    <div class="sep"></div>
    <button class="tool" disabled={!bin.items.length} onclick={() => forget(bin.items, true)}>{t`Empty Recycle Bin`}</button>
  </div>
  <!-- svelte-ignore a11y_no_noninteractive_tabindex, a11y_click_events_have_key_events, a11y_no_noninteractive_element_interactions -->
  <div class="files sunken" tabindex="0" role="group" aria-label={t`Files`} data-scroll onpointerdown={(e) => band(e, (ids) => (selected = ids), selected)}
    onclick={(e) => !(e.target as Element).closest('[data-name], th') && (selected = [])}>
    {#if bin.error}<p class="hint"><Icon name="error" /> {bin.error}</p>
    {:else if !bin.loaded}<p class="hint">{t`Loading...`}</p>
    {:else if !bin.items.length}<p class="hint muted">{t`The Recycle Bin is empty.`}</p>
    {:else}
      <table class="list">
        <thead><tr><th>{t`Name`}</th><th>{t`Original location`}</th><th>{t`Date deleted`}</th><th>{t`Size`}</th></tr></thead>
        <tbody>
          {#each bin.items as x (x.id)}
            <tr class={{ sel: selected.includes(x.id) }} data-name={x.id} onclick={(e) => click(e, x.id)} oncontextmenu={(e) => menu(e, x)}>
              <td><Icon name={iconOf({ name: basename(x.path), dir: x.dir } as FileEntry)} /> {basename(x.path)}</td><td>{parent(x.path)}</td><td>{date(x.time)}</td><td class="num">{x.dir ? '' : bytes(x.size)}</td>
            </tr>
          {/each}
        </tbody>
      </table>
    {/if}
  </div>
  <div class="status">
    <span class="grow">{chosen.length ? t`${chosen.length} selected` : bin.items.length === 1 ? t`1 item` : t`${bin.items.length} items`}</span>
    {#if days > 0}<span>{t`Items are deleted permanently after ${days} days`}</span>{/if}
  </div>
</div>

<style>
  .bin { flex: 1; min-height: 0; display: flex; flex-direction: column; }
  .files { flex: 1; min-height: 0; padding: 2px; overflow: auto; outline: 0; }
  .hint { padding: 12px; } .num { text-align: right; }
</style>
