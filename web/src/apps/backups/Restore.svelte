<script lang="ts">
  import { t } from '../../lib/i18n'
  import { get } from '../../lib/api'
  import { confirm, showError } from '../../lib/dialogs.svelte'
  import { join } from '../../lib/format'
  import { job, versionDate } from '../../lib/storage'
  import type { Backup } from '../../lib/types'
  import { close, open, type Win } from '../../lib/windows/wm.svelte'
  import PathInput from '../../ui/PathInput.svelte'
  let { win, backup: b }: { win: Win; backup: Backup } = $props()
  let versions = $state<string[] | null>(null)
  let version = $state('')
  let path = $state('')
  let part = $state('')
  let place = $state('original')
  let to = $state('')
  $effect(() => {
    if (b.versions) get<string[]>(`/backups/${b.id}/versions`).then((v) => ((versions = v.reverse()), (version = v[0] ?? '')), (e) => ((versions = []), showError(e, t`Restore`)))
  })
  async function start() {
    const from = part.trim() || path
    const what = from || t`everything in this backup`
    if (place === 'original' && !(await confirm(t`Put ${what} back in its original place?\n\nFiles that changed since then are replaced with the version from the backup. Files that are new since then stay.`, t`Restore`, t`Restore`, 'warning'))) return
    close(win)
    await job(`/backups/${b.id}/restore`, { version, path: from, to: place === 'original' ? '' : to.trim() }, t`Restore`)
  }
  const look = () => open('explorer', { path: b.versions ? join(b.dest, version) : b.dest }, { icon: 'folder' })
</script>

<div class="body col">
  <div class="form">
    {#if b.versions}<label for="v{win.id}">{t`Version:`}</label><select id="v{win.id}" bind:value={version} disabled={!versions?.length}>{#each versions ?? [] as v (v)}<option value={v}>{versionDate(v)}</option>{:else}<option>{versions ? t`None yet` : t`Loading...`}</option>{/each}</select>{/if}
    <label for="w{win.id}">{t`Restore:`}</label><select id="w{win.id}" bind:value={path}><option value="">{t`Everything`}</option>{#each b.sources as s (s)}<option value={s}>{s}</option>{/each}</select>
    <label for="o{win.id}">{t`Or only:`}</label><input id="o{win.id}" type="text" bind:value={part} placeholder={t`${b.sources[0]}/one file or folder`} spellcheck="false" />
  </div>
  {#if b.here}<div><button disabled={b.versions && !version} onclick={look}>{t`Look inside the backup`}</button></div>{/if}
  <fieldset><legend>{t`Put the files`}</legend>
    <label class="check"><input type="radio" value="original" bind:group={place} />{t`Back in their original place`}</label>
    <label class="check"><input type="radio" value="other" bind:group={place} />{t`In another folder:`}</label>
    <div class="sub"><PathInput bind:value={to} label={t`Restore to`} disabled={place === 'original'} /></div>
  </fieldset>
  <span class="grow"></span>
  <div class="row end"><button class="default" disabled={(b.versions && !version) || (place === 'other' && !to.trim())} onclick={start}>{t`Restore`}</button><button onclick={() => close(win)}>{t`Cancel`}</button></div>
</div>

<style>.body { gap: 10px; } fieldset { margin: 0; } label.check { margin: 4px 0; } .sub { margin-left: 19px; }</style>
