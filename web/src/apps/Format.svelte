<script lang="ts">
  import { post } from '../lib/api'
  import { showError } from '../lib/dialogs.svelte'
  import { bytes } from '../lib/format'
  import { follow } from '../lib/jobs.svelte'
  import type { Device, JobView } from '../lib/types'
  import { close, type Win } from '../lib/wm.svelte'
  import Icon from '../ui/Icon.svelte'
  let { win, device: d, done }: { win: Win; device: Device; done: () => void } = $props()
  let fstype = $state('ext4')
  let label = $state('')
  let mount = $state(true)
  let confirm = $state('')
  let mountAt = $state('/mnt/disk1')
  async function start() {
    try {
      const job = await post<JobView>('/disks/format', { device: d.path, size: d.size, serial: d.serial ?? '', uuid: d.uuid ?? '', fstype, label, confirm, mountAt: mount ? mountAt : '' })
      close(win)
      await follow(job)
      done()
    } catch (e) {
      showError(e, 'Format')
    }
  }
</script>

<div class="body">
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
  <input id="c{win.id}" type="text" bind:value={confirm} autocomplete="off" style="width: 100%; margin: 4px 0 12px" />
  <div class="row end"><button disabled={confirm !== d.name} onclick={start}>Erase & Format</button><button onclick={() => close(win)}>Cancel</button></div>
</div>

<style>.warn { gap: 12px; margin-bottom: 12px; }</style>
