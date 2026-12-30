<script lang="ts">
  // Name and kind of a new archive.
  import { t } from '../../lib/i18n'
  import { compress } from '../../lib/files.svelte'
  import { basename, join } from '../../lib/format'
  import { close, type Win } from '../../lib/windows/wm.svelte'
  let { win, dir, names }: { win: Win; dir: string; names: string[] } = $props()
  const KEY = 's95-archive'
  const formats = { zip: t`Zip`, '7z': t`7z, smaller`, 'tar.gz': t`tar.gz, for Linux`, 'tar.xz': t`tar.xz, smaller, for Linux`, 'tar.zst': t`tar.zst, fast, for Linux` }
  // svelte-ignore state_referenced_locally
  let name = $state(names.length === 1 ? names[0]!.replace(/(.)\.[^. ]{1,5}$/, '$1') : basename(dir).replace('/', '') || t`Archive`)
  const last = localStorage.getItem(KEY) ?? ''
  let format = $state(last in formats ? last : 'zip')

  function ok(e: SubmitEvent) {
    e.preventDefault()
    localStorage.setItem(KEY, format)
    void close(win)
    void compress(names.map((n) => join(dir, n)), dir, name.trim(), format)
  }
</script>

<form class="body col" onsubmit={ok}>
  <div class="form">
    <label for="n{win.id}">{t`Name:`}</label><input id="n{win.id}" type="text" bind:value={name} spellcheck="false" />
    <label for="f{win.id}">{t`Kind:`}</label><select id="f{win.id}" bind:value={format}>{#each Object.entries(formats) as [id, label] (id)}<option value={id}>{label}</option>{/each}</select>
  </div>
  <span class="grow"></span>
  <div class="row end"><button class="default" disabled={!name.trim()}>{t`Compress`}</button><button type="button" onclick={() => close(win)}>{t`Cancel`}</button></div>
</form>
