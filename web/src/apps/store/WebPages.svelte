<script lang="ts" module>
  import type { Container, WebPage } from '../../lib/types'
  /** What the user changed of a page, and how it was found. */
  export interface Row { key: string; name: string; url: string; hidden: boolean; found?: WebPage }
</script>

<script lang="ts">
  // The web pages of an app in its Properties. One of them is always the default.
  import { webUrl } from '../../lib/format'
  import { t } from '../../lib/i18n'
  let { c, page = $bindable(), pages = $bindable() }: { c: Container; page: string; pages: Row[] } = $props()
  const uid = $props.id()
  const shown = $derived(pages.filter((p) => !p.hidden))

  function add() {
    let n = 1
    while (pages.some((p) => p.key === 'own' + n)) n++
    pages.push({ key: 'own' + n, name: '', url: '', hidden: false })
  }
  function remove(p: Row) {
    if (page === p.key) page = 'main'
    if (p.key.startsWith('own')) pages.splice(pages.indexOf(p), 1)
    else p.hidden = true
  }
  function reset() {
    pages = pages.filter((p) => p.key === 'main' || p.found).map((p) => ({ ...p, name: '', url: '', hidden: false }))
    page = 'main'
  }
  const where = (p: Row) => (p.found ? (webUrl(c, location.hostname, p.found) ?? '') : p.key === 'main' ? t`none found; enter one here` : p.key.startsWith('own') ? 'https://...' : t`not found at the moment`)
  const called = (p: Row) => p.found?.name || (p.found?.port ? t`Port ${p.found.port}` : /^\d/.test(p.key) ? t`Port ${p.key}` : p.key === 'main' ? c.title : '')
</script>

<div class="rows">
  <div class="heads"><b>{t`Name`}</b><b>{t`Web address`}</b></div>
  {#each shown as p (p.key)}
    <div class="line"><input type="radio" name="p{uid}" value={p.key} bind:group={page} disabled={!p.found && !p.url && page !== p.key} title={t`Default page`} aria-label={t`Default page`} />
      <input class="grow" type="text" bind:value={p.name} placeholder={called(p)} aria-label={t`Name`} />
      <input class="grow wide" type="text" inputmode="url" bind:value={p.url} placeholder={where(p)} aria-label={t`Web address`} spellcheck="false" autocapitalize="off" />
      <button type="button" class="x" disabled={p.key === 'main'} title={t`Remove`} aria-label={t`Remove`} onclick={() => remove(p)}>&#215;</button></div>
  {/each}
</div>
<div class="row"><button type="button" onclick={add}>{t`Add page`}</button><span class="grow"></span><button type="button" onclick={reset}>{t`Defaults`}</button></div>
<p class="muted">{t`The marked page opens with the icon. The others are in its right-click menu.`}</p>

<style>
  .rows { display: flex; flex-direction: column; gap: 5px; margin-bottom: 8px; }
  .heads { display: grid; grid-template-columns: 1fr 1.6fr; gap: 5px; padding: 0 27px 0 20px; }
  .line { display: flex; align-items: center; gap: 5px; } .line input[type='text'] { width: 0; min-width: 0; } .wide { flex: 1.6; }
  p { margin: 8px 0 0; } .x { min-width: 22px; padding-left: 0; padding-right: 0; flex: none; }
</style>
