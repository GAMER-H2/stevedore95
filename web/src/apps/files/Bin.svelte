<script lang="ts">
  // What was deleted, in File Explorer.
  import { t } from '../../lib/i18n'
  import { forget, restore } from '../../lib/files.svelte'
  import { iconOf } from '../../lib/kinds'
  import { basename, bytes, date, parent } from '../../lib/format'
  import { bin } from '../../lib/recycle.svelte'
  import { tapped } from '../../lib/touch'
  import type { FileEntry, Recycled } from '../../lib/types'
  import Icon from '../../ui/Icon.svelte'
  import { showMenu } from '../../ui/menu.svelte'
  let { selected = $bindable(), chosen }: { /** IDs. */ selected: string[]; chosen: Recycled[] } = $props()
  let anchor = ''
  const marked = $derived(new Set(selected))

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
</script>

{#if bin.error}<p class="hint"><Icon name="error" /> {bin.error}</p>
{:else if !bin.loaded}<p class="hint">{t`Loading...`}</p>
{:else if !bin.items.length}<p class="hint muted">{t`The Recycle Bin is empty.`}</p>
{:else}
  <table class="list">
    <thead><tr><th>{t`Name`}</th><th>{t`Original location`}</th><th>{t`Date deleted`}</th><th>{t`Size`}</th></tr></thead>
    <tbody>
      {#each bin.items as x (x.id)}
        <tr class={{ sel: marked.has(x.id) }} data-name={x.id} onclick={(e) => click(e, x.id)} oncontextmenu={(e) => menu(e, x)}>
          <td><Icon name={iconOf({ name: basename(x.path), dir: x.dir } as FileEntry)} /> {basename(x.path)}</td><td>{parent(x.path)}</td><td>{date(x.time)}</td><td class="num">{x.dir ? '' : bytes(x.size)}</td>
        </tr>
      {/each}
    </tbody>
  </table>
{/if}

<style>
  .hint { padding: 12px; } .num { text-align: right; }
</style>
