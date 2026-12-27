<script lang="ts">
  // Replaces a disk of a RAID array, or lost disks of the SnapRAID protection.
  import { get } from '../lib/api'
  import { showError } from '../lib/dialogs.svelte'
  import { bytes } from '../lib/format'
  import { dataDisks, diskRef, freeDisks, freeFolder, job } from '../lib/storage'
  import type { Overview, ParityDisk, RaidArray } from '../lib/types'
  import { close, type Win } from '../lib/wm.svelte'
  import EraseLock from '../ui/EraseLock.svelte'
  let { win, overview, array, old = '', lost, done }: { win: Win; overview: Overview; array?: RaidArray; old?: string; lost?: ParityDisk[]; done: () => void } = $props()
  // svelte-ignore state_referenced_locally
  let o = $state(overview)
  /** Which disk takes the place of which. */
  // svelte-ignore state_referenced_locally
  let from = $state<string[]>((lost ?? ['']).map(() => ''))
  let confirm = $state('')
  const used = $derived([...(o.parity?.data ?? []), ...(o.parity?.parity ?? [])].map((d) => d.path))
  const free = $derived(freeDisks(o))
  /** For a lost disk, one that is mounted already and still empty also works. */
  const ready = $derived(lost ? dataDisks(o).filter((d) => !d.pool && !used.includes(d.mounts[0]!) && d.used < d.total * 0.02) : [])
  const erase = $derived(from.map((f) => free.find((d) => d.path === f)).filter((d) => !!d))
  const names = $derived(erase.map((d) => d.name).join(' '))
  const complete = $derived(from.every((f, i) => f && from.indexOf(f) === i))
  const load = () => get<Overview>('/disks').then((x) => (o = x), showError)
  async function start() {
    close(win)
    if (array) await job('/disks/raid-replace', { array: array.device.path, old, new: diskRef(erase[0]!), confirm }, 'Replace a Disk')
    else {
      const disks: ParityDisk[] = [], taken: string[] = []
      for (const [i, f] of from.entries()) {
        const disk = free.find((d) => d.path === f)
        let path = f
        if (disk) {
          taken.push((path = freeFolder(o, 'disk', taken)))
          if (!(await job('/disks/format', { ...diskRef(disk), fstype: 'ext4', label: '', confirm: disk.name, mountAt: path }, 'Replace a Disk'))) return done()
        }
        disks.push({ name: lost![i]!.name, path })
      }
      await job('/parity/rebuild', { disks }, 'Replace a Disk')
    }
    done()
  }
</script>

<div class="body col">
  {#if array}<p>{old ? `The new disk takes the place of ${old} in ${array.name}.` : `The new disk fills the empty place in ${array.name}.`} The array stays usable while the new disk is filled, which can take many hours.</p>
  {:else}<p>The files that were on <b>{lost!.map((d) => d.path).join(' and ')}</b> are worked out from the other disks and written to the new {lost!.length > 1 ? 'ones' : 'one'}. This can take many hours. Leave the other disks alone in the meantime.</p>{/if}
  <div class="form">{#each from as _, i (i)}<label for="d{win.id}-{i}">{lost && lost.length > 1 ? `For ${lost[i]!.path}:` : 'New disk:'}</label><select id="d{win.id}-{i}" bind:value={from[i]}>
    <option value="" disabled>Choose a disk</option>
    {#each free as d (d.path)}<option value={d.path}>{d.name}: {d.model} {bytes(d.size)}, will be erased</option>{/each}
    {#each ready as d (d.path)}<option value={d.mounts[0]}>{d.mounts[0]}: empty, {bytes(d.total)}</option>{/each}
  </select>{/each}</div>
  {#if !free.length && !ready.length}<p class="muted">No free disk was found. Connect the new one and press Look again.</p>{/if}
  {#if erase.length}
    {#if !o.erasing}<EraseLock unlocked={() => (load(), done())} />{/if}
    <label for="c{win.id}">Everything on {erase.map((d) => d.name + (d.serial ? ` (serial ${d.serial})` : '')).join(' and ')} will be erased. Type <b>{names}</b> to confirm:</label><input id="c{win.id}" type="text" bind:value={confirm} autocomplete="off" disabled={!o.erasing} />
  {/if}
  <span class="grow"></span>
  <div class="row"><button onclick={load}>Look again</button><span class="grow"></span><button class="default" disabled={!complete || (!!erase.length && (!o.erasing || confirm.trim() !== names))} onclick={start}>Replace</button><button onclick={() => close(win)}>Cancel</button></div>
</div>

<style>.body { gap: 10px; } p { margin: 0; } select { min-width: 0; }</style>
