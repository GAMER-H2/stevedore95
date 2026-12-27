<script lang="ts">
  // "My Computer": merged drives, RAID arrays and physical disks.
  import { get, post } from '../lib/api'
  import { alert, confirm, prompt, showError } from '../lib/dialogs.svelte'
  import { bytes, percent } from '../lib/format'
  import { session } from '../lib/session.svelte'
  import { freeFolder, job as run, setErasing } from '../lib/storage'
  import type { Device, Overview, Pool, RaidArray } from '../lib/types'
  import { open } from '../lib/wm.svelte'
  import Icon from '../ui/Icon.svelte'
  let { go }: { go: (path: string) => void } = $props()
  let data = $state<Overview | null>(null)
  let error = $state('')

  async function load() {
    try {
      data = await get<Overview>('/disks')
      error = ''
    } catch (e) {
      error = (e as Error).message
    }
  }
  load()

  async function job(path: string, body: object = {}) {
    await run(path, body, 'Disks')
    await load()
  }
  async function unmount(d: Device) {
    const where = d.mounts[0] ?? 'its folder'
    if (await confirm(`Unmount ${d.path} from ${where}?\n\nIts files stay on the disk, but apps using ${where} will lose access. It will no longer be mounted at startup.`, 'Unmount', 'Unmount', 'warning')) await job('/disks/unmount', { device: d.path })
  }
  async function removePool(p: Pool) {
    if (await confirm(`Remove the merged drive ${p.mountpoint}?\n\nNo files are deleted: they stay on the individual disks. Apps using ${p.mountpoint} will lose access, so stop them first.`, 'Remove Merged Drive', 'Remove', 'warning')) await job('/disks/pool-remove', { mountpoint: p.mountpoint })
  }
  const wizard = (pool?: Pool) => open('pool', { pool, overview: data, done: load }, pool ? { title: `Change ${pool.mountpoint}` } : {})
  const share = (path: string) => open('share', { path })
  const erasing = async (on: boolean) => (await setErasing(on), await load())
  const format = (d: Device) => open('format', { device: d, overview: data, folder: freeFolder(data!, 'disk'), done: load }, { title: `Format ${d.name}` })
  /** Asks for a disk's or array's name before something is erased. */
  async function typed(message: string, title: string, name: string) {
    const got = await prompt(`${message}\n\nType ${name} to confirm:`, title)
    if (got !== null && got.trim() !== name) await alert('That name is not right, so nothing was changed.', title)
    return got?.trim() === name
  }
  async function forget(d: Device) {
    if (await typed(`Free ${d.name} for a new use?\n\nIt was part of a RAID array. Anything left of that array on this disk is erased for good.`, 'Free This Disk', d.name)) await job('/disks/raid-forget', { device: d.path, confirm: d.name })
  }
  async function takeApart(a: RaidArray) {
    if (await typed(`Take the array ${a.name} apart?\n\nAll files on it are erased for good, and its disks become free.`, 'Take Array Apart', a.name)) await job('/disks/raid-remove', { device: a.device.path, confirm: a.name })
  }
  async function drop(a: RaidArray, disk: string) {
    if (await confirm(`Take the failed disk ${disk} out of ${a.name}?\n\nAfterwards it can be unplugged, or erased and tried again.`, 'RAID', 'Take Out', 'warning')) await job('/disks/raid-drop', { device: a.device.path, target: disk })
  }
  async function gone(m: string) {
    if (await confirm(`Forget the disk at ${m}?\n\nUse this if it is gone for good. If you connect it again later, you can mount it like a new one. Its files are not touched.`, 'Forget Disk', 'Forget', 'warning')) await job('/disks/forget', { device: m })
  }
  const check = (a: RaidArray) => post('/disks/raid-check', { device: a.device.path }).then(load, (e) => showError(e, 'RAID'))
  const swap = (a: RaidArray, old = '') => open('replace', { overview: data, array: a, old, done: load })
  /** Partitions and volumes at any depth, or the disk itself when it has none. */
  const volumes = (d: Device): Device[] => (d.children.length ? d.children.flatMap(volumes) : [d])
  /** Leaves out the tiny boot partition that never holds files. */
  const shown = (d: Device) => volumes(d).filter((v) => v === d || v.fstype || v.size > 2 ** 24)
</script>

{#snippet meter(used: number, total: number)}
  {const p = $derived(percent(used, total))}
  <div class={['bar', { full: p >= 90 }]} role="meter" aria-label="Space used" aria-valuemin="0" aria-valuemax="100" aria-valuenow={p}><i style:width="{p}%"></i></div>
{/snippet}

{#snippet volume(v: Device, whole: boolean)}
  <div class="volume">
    <div class="row wrap">
      <span class="grow">{whole ? '' : v.name + ': '}{v.label ? `"${v.label}" ` : ''}{v.array ? `Part of the array ${data?.arrays.find((a) => a.device.path === v.array)?.name ?? v.array}` : v.leftover ? 'Part of an old RAID array' : v.fstype || (whole ? 'Empty disk' : 'No filesystem')}, {bytes(v.size)}{v.mounts.length ? ` at ${v.mounts[0]}` : ''}{v.pool ? `, in merged drive ${v.pool}` : ''}</span>
      {#if v.mounts.length}<button onclick={() => go(v.mounts[0]!)}>Open</button>{/if}
      {#if v.locked === 'system disk'}<span class="muted">System</span>
      {:else if v.leftover}<button disabled={!data?.erasing} title={data?.erasing ? '' : 'Erasing disks is locked, see below'} onclick={() => forget(v)}>Free this disk...</button>
      {:else if v.mounts.length || v.atBoot}{#if v.mounts.length}<button onclick={() => share(v.mounts[0]!)}>Share...</button>{/if}<button disabled={!!v.pool} title={v.pool ? 'Take it out of the merged drive first' : ''} onclick={() => unmount(v)}>Unmount...</button>
      {:else if v.uuid && !v.locked && !v.array}<button onclick={() => open('mount', { device: v, done: load }, { title: `Mount ${v.name}` })}>Mount...</button>
      {:else if v.locked && !whole && !v.array}<span class="muted">{v.locked}</span>{/if}
    </div>
    {#if v.total}{@render meter(v.used, v.total)}<div>{bytes(v.free)} free of {bytes(v.total)}</div>{/if}
  </div>
{/snippet}

<div class="computer">
  {#if error}<p><Icon name="error" /> {error}</p><button onclick={load}>Try again</button>
  {:else if !data}<p>Looking for disks...</p>
  {:else}
    {#if data.warning}<p><Icon name="warning" /> {data.warning}</p>{/if}
    <div class="row head"><b class="grow">Merged drives</b>
      {#if data.hasMergerfs}<button onclick={() => wizard()}>New merged drive...</button>{/if}<button onclick={() => open('setup', { done: load })}>Setup Wizard...</button></div>
    {#if !data.hasMergerfs}
      <div class="tip"><span class="grow">A merged drive shows several disks as one big folder. Each disk keeps its own files and stays readable on its own. It needs mergerfs.</span><button onclick={() => job('/tools/mergerfs')}>Install mergerfs</button></div>
    {:else if !data.pools.length}<p class="muted">None yet. A merged drive shows several disks as one big folder.</p>{/if}
    {#each data.pools as p (p.mountpoint)}
      <section>
        <Icon name="pool" size={32} />
        <div class="grow">
          <div class="row wrap"><b class="grow">{p.mountpoint}</b>
            <button disabled={!p.mounted} onclick={() => go(p.mountpoint)}>Open</button>
            <button disabled={!p.mounted} onclick={() => share(p.mountpoint)}>Share...</button>
            <button disabled={!p.managed || !data.hasMergerfs} title={p.managed ? '' : 'Set up by hand in fstab'} onclick={() => wizard(p)}>Change...</button>
            <button onclick={() => removePool(p)}>Remove...</button></div>
          {#if p.mounted}{@render meter(p.used, p.total)}<div>{bytes(p.free)} free of {bytes(p.total)}</div>{:else}<div class="bad">Not mounted</div>{/if}
          <ul>{#each p.branches as b (b.path)}<li>{b.path}{b.mode === 'RW' ? '' : b.mode === 'RO' ? ' (read-only)' : ' (no new files)'}: {b.mounted ? `${bytes(b.free)} free of ${bytes(b.total)}` : 'no disk mounted here'}</li>{/each}</ul>
        </div>
      </section>
    {/each}

    <div class="row head"><b class="grow">RAID arrays</b>{#if data.hasMdadm}<button onclick={() => open('raid', { overview: data, done: load })}>New array...</button>{/if}</div>
    {#if !data.hasMdadm}<div class="tip"><span class="grow">RAID keeps files available when a disk fails, by writing them to several disks at once. It needs mdadm.</span><button onclick={() => job('/tools/mdadm')}>Install mdadm</button></div>
    {:else if !data.arrays.length}<p class="muted">None.</p>{/if}
    {#each data.arrays as a (a.device.path)}
      <section>
        <Icon name="shield" size={32} />
        <div class="grow">
          <div class="row wrap"><span class="grow"><b>{a.name}</b> <span class="muted">{a.level.replace('raid', 'RAID ')}, {bytes(a.device.size)}, {a.device.path}</span></span>
            <button disabled={!!a.busy} title="Reads all disks and compares them" onclick={() => check(a)}>Check</button><button disabled={!!a.device.pool} title={a.device.pool ? 'Take it out of the merged drive first' : ''} onclick={() => takeApart(a)}>Take apart...</button></div>
          {#if a.active < a.slots}<div class="bad">{a.active} of {a.slots} disks are working. {a.busy ? 'The new disk is being filled.' : 'Replace the failed disk soon.'} {#if !a.busy}<button onclick={() => swap(a)}>Add a disk...</button>{/if}</div>{/if}
          {#if a.busy}<div>{a.busy}, {a.percent}% done</div>{@render meter(a.percent, 100)}{/if}
          <ul>{#each a.disks as m (m.path)}<li>{m.path}: {m.state} {#if m.path.startsWith('/dev/')}{#if /faulty/.test(m.state)}<button class="mini" onclick={() => drop(a, m.path)}>Take out...</button>{:else if a.active >= a.slots && !a.busy}<button class="mini" onclick={() => swap(a, m.path)}>Replace...</button>{/if}{/if}</li>{/each}</ul>
          {@render volume(a.device, true)}
        </div>
      </section>
    {/each}
    {#each data.zfs as z (z.name)}
      <section><Icon name="pool" size={32} /><div class="grow"><b>{z.name}</b> <span class="muted">ZFS pool, {z.health.toLowerCase()}. Stevedore95 only shows these.</span>{@render meter(z.used, z.size)}<div>{bytes(z.free)} free of {bytes(z.size)}</div></div></section>
    {/each}

    <div class="row head"><b class="grow">Physical disks</b><button onclick={load}>Refresh</button></div>
    {#each data.disks as d (d.path)}
      <section>
        <Icon name="disk" size={32} />
        <div class="grow">
          <div class="row wrap"><span class="grow"><b>{d.model || d.name}</b> <span class="muted">{d.path}, {bytes(d.size)} {d.ssd ? 'SSD' : 'hard disk'}{d.bus ? `, ${d.bus.toUpperCase()}` : ''}</span></span>
            {#if data.hasSmart}<button onclick={() => open('health', { device: d.path }, { title: `${d.name} Health` })}>Health...</button>{/if}
            <button disabled={!!d.locked} title={d.locked ? `Can't format: ${d.locked}` : 'Erase the whole disk'} onclick={() => format(d)}>Format...</button></div>
          {#each shown(d) as v (v.path)}
            {@render volume(v, v === d)}
          {/each}
        </div>
      </section>
    {:else}<p class="muted">No disks found.</p>{/each}
    {#each data.missing as m (m)}
      <section><Icon name="warning" size={32} /><div class="grow row wrap"><span class="grow"><b>{m}</b> <span class="muted">The disk that belongs here isn't connected.</span></span><button onclick={() => job('/disks/attach', { device: m })}>Try again</button><button onclick={() => gone(m)}>Forget...</button></div></section>
    {/each}
    {#if !data.hasSmart}<div class="tip"><span class="grow">Install smartmontools to see disk health and temperature.</span><button onclick={() => job('/tools/smartmontools')}>Install</button></div>{/if}
    <div class="row head"><b class="grow">Erasing disks</b>{#if session.user?.role === 'owner'}<button onclick={() => erasing(!data!.erasing)}>{data.erasing ? 'Lock' : 'Allow...'}</button>{/if}</div>
    <p class="muted">{data.erasing ? 'Allowed for admins. Formatting and RAID ask for the name of the disk before anything is erased.' : `Locked: no disk can be formatted or put into a RAID array.${session.user?.role === 'owner' ? '' : ' The owner of this server can allow it.'}`}</p>
  {/if}
</div>

<style>
  .computer { padding: 8px; }
  .head { margin: 6px 0; padding-bottom: 4px; border-bottom: 1px solid var(--shadow); min-height: 27px; }
  section { display: flex; gap: 10px; padding: 8px 2px; }
  .volume { padding: 5px 0 0; }
  .bar { margin: 4px 0 3px; max-width: 360px; }
  .tip { display: flex; align-items: center; gap: 10px; padding: 8px; background: var(--tip); border: 1px solid #000; margin: 6px 0; }
  .mini { min-width: 0; min-height: 0; padding: 0 6px; }
  .bad { color: #c00000; margin: 3px 0; }
  ul { margin: 4px 0 0; padding-left: 18px; } p { padding: 4px 0; }
</style>
