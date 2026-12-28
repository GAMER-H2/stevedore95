<script lang="ts">
  import { t } from '../../lib/i18n'
  import { bytes } from '../../lib/format'
  import { diskRef, job } from '../../lib/storage'
  import type { Device, Overview } from '../../lib/types'
  import { close, type Win } from '../../lib/windows/wm.svelte'
  import EraseLock from './EraseLock.svelte'
  import Icon from '../../ui/Icon.svelte'
  let { win, device: d, overview, folder, done }: { win: Win; device: Device; overview: Overview; folder: string; done: () => void } = $props()
  let fstype = $state('ext4')
  let label = $state('')
  let mount = $state(true)
  let confirm = $state('')
  // svelte-ignore state_referenced_locally
  let mountAt = $state(folder)
  // svelte-ignore state_referenced_locally
  let erasing = $state(overview.erasing)
  async function start() {
    close(win)
    await job('/disks/format', { ...diskRef(d), fstype, label, confirm, mountAt: mount ? mountAt : '' }, t`Format`)
    done()
  }
</script>

<div class="body col">
  {#if !erasing}<EraseLock unlocked={() => ((erasing = true), done())} />{/if}
  <div class="row warn"><Icon name="warning" size={32} /><div class="selectable"><b>{t`Everything on this disk will be erased.`}</b><br />{d.model || t`Disk`}, {bytes(d.size)}, {d.path}{d.serial ? t`, serial ${d.serial}` : ''}</div></div>
  <fieldset><legend>{t`New filesystem`}</legend>
    <div class="form">
      <label for="f{win.id}">{t`Type:`}</label><select id="f{win.id}" bind:value={fstype}><option value="ext4">{t`ext4 (recommended)`}</option><option value="xfs">{t`XFS (large files)`}</option></select>
      <label for="l{win.id}">{t`Label:`}</label><input id="l{win.id}" type="text" maxlength="12" bind:value={label} placeholder={t`optional`} />
    </div></fieldset>
  <fieldset><legend>{t`Afterwards`}</legend>
    <label class="check"><input type="checkbox" bind:checked={mount} />{t`Mount it now and at every startup`}</label>
    <div class="form" style="margin-top: 8px"><label for="m{win.id}">{t`Folder:`}</label><input id="m{win.id}" type="text" bind:value={mountAt} disabled={!mount} /></div></fieldset>
  <label for="c{win.id}">{t`Type`} <b>{d.name}</b> {t`to confirm:`}</label>
  <input id="c{win.id}" type="text" bind:value={confirm} autocomplete="off" disabled={!erasing} />
  <span class="grow"></span>
  <div class="row end"><button disabled={!erasing || confirm !== d.name} onclick={start}>{t`Erase & Format`}</button><button onclick={() => close(win)}>{t`Cancel`}</button></div>
</div>

<style>.body { gap: 8px; } .warn { gap: 12px; } fieldset { margin: 0; }</style>
