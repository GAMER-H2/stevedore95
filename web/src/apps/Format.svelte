<script lang="ts">
  import { bytes } from '../lib/format'
  import { diskRef, job } from '../lib/storage'
  import type { Device, Overview } from '../lib/types'
  import { close, type Win } from '../lib/wm.svelte'
  import EraseLock from '../ui/EraseLock.svelte'
  import Icon from '../ui/Icon.svelte'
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
    await job('/disks/format', { ...diskRef(d), fstype, label, confirm, mountAt: mount ? mountAt : '' }, 'Format')
    done()
  }
</script>

<div class="body col">
  {#if !erasing}<EraseLock unlocked={() => ((erasing = true), done())} />{/if}
  <div class="row warn"><Icon name="warning" size={32} /><div class="selectable"><b>Everything on this disk will be erased.</b><br />{d.model || 'Disk'}, {bytes(d.size)}, {d.path}{d.serial ? `, serial ${d.serial}` : ''}</div></div>
  <fieldset><legend>New filesystem</legend>
    <div class="form">
      <label for="f{win.id}">Type:</label><select id="f{win.id}" bind:value={fstype}><option value="ext4">ext4 (recommended)</option><option value="xfs">XFS (large files)</option></select>
      <label for="l{win.id}">Label:</label><input id="l{win.id}" type="text" maxlength="12" bind:value={label} placeholder="optional" />
    </div></fieldset>
  <fieldset><legend>Afterwards</legend>
    <label class="check"><input type="checkbox" bind:checked={mount} />Mount it now and at every startup</label>
    <div class="form" style="margin-top: 8px"><label for="m{win.id}">Folder:</label><input id="m{win.id}" type="text" bind:value={mountAt} disabled={!mount} /></div></fieldset>
  <label for="c{win.id}">Type <b>{d.name}</b> to confirm:</label>
  <input id="c{win.id}" type="text" bind:value={confirm} autocomplete="off" disabled={!erasing} />
  <span class="grow"></span>
  <div class="row end"><button disabled={!erasing || confirm !== d.name} onclick={start}>Erase & Format</button><button onclick={() => close(win)}>Cancel</button></div>
</div>

<style>.body { gap: 8px; } .warn { gap: 12px; } fieldset { margin: 0; }</style>
