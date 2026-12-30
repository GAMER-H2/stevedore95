<script lang="ts">
  // File Explorer: one folder, or several in tabs.
  import { t } from '../../lib/i18n'
  import { basename } from '../../lib/format'
  import type { Win } from '../../lib/windows/wm.svelte'
  import { BIN, binName } from '../../lib/recycle.svelte'
  import FolderView, { HOME } from './FolderView.svelte'

  /** An empty path is My Computer. */
  let { win, path = '', tabs: first, at = 0 }: { win: Win; path?: string; tabs?: string[]; at?: number } = $props()
  let nextId = 0
  // svelte-ignore state_referenced_locally
  let tabs = $state((first ?? [path]).map((p) => ({ id: nextId++, path: p || HOME })))
  // svelte-ignore state_referenced_locally
  let current = $state(tabs[at]?.id ?? 0)

  const called = (p: string) => (p === HOME ? HOME : p === BIN ? binName : basename(p))
  function add(p: string) {
    const i = tabs.findIndex((x) => x.id === current)
    tabs.splice(i + 1, 0, { id: nextId++, path: p })
    current = tabs[i + 1]!.id
  }
  function shut(id: number) {
    const i = tabs.findIndex((x) => x.id === id)
    tabs.splice(i, 1)
    if (current === id) current = tabs[Math.min(i, tabs.length - 1)]!.id
  }
  // svelte-ignore state_referenced_locally
  win.keep = () => ({ tabs: tabs.map((x) => (x.path === HOME ? '' : x.path)), at: tabs.findIndex((x) => x.id === current) })
</script>

{#if tabs.length > 1}
  <div class="tabs strip" role="tablist">
    {#each tabs as x (x.id)}
      <!-- svelte-ignore a11y_click_events_have_key_events -->
      <button role="tab" aria-selected={x.id === current} class={{ sel: x.id === current }} title={x.path === BIN ? binName : x.path} data-spring={x.id === current ? undefined : ''} onclick={() => (current = x.id)}
        onmousedown={(e) => e.button === 1 && e.preventDefault()} onauxclick={(e) => e.button === 1 && shut(x.id)}>
        <span class="text">{called(x.path)}</span>
        <!-- svelte-ignore a11y_no_static_element_interactions -->
        <span class="x" title={t`Close tab`} onclick={(e) => (e.stopPropagation(), shut(x.id))}><svg class="px" width="8" height="7"><path d="M0 0h2v1h1v1h2V1h1V0h2v1H7v1H6v1H5v1h1v1h1v1h1v1H6V6H5V5H3v1H2v1H0V6h1V5h1V4h1V3H2V2H1V1H0z" /></svg></span>
      </button>
    {/each}
  </div>
{/if}
{#each tabs as x (x.id)}
  <div class={['view', { panel: tabs.length > 1, away: x.id !== current }]}><FolderView {win} bind:path={x.path} shown={x.id === current} tab={add} /></div>
{/each}

<style>
  .strip { flex: none; flex-wrap: nowrap; padding: 2px 2px 0; }
  .strip button, .strip button:not(:disabled):active { flex: 0 1 auto; max-width: 180px; padding-right: 5px; }
  .strip .text { flex: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; text-align: left; }
  .x { flex: none; padding: 2px; line-height: 0; } .x:hover { box-shadow: inset -1px -1px var(--shadow), inset 1px 1px var(--hi); }
  .view { flex: 1; min-height: 0; display: flex; flex-direction: column; } .view.panel { padding: 2px; } .away { display: none; }
</style>
