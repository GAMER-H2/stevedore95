<script lang="ts">
  // "My Computer": merged drives, RAID arrays and physical disks.
  import { t, tr } from '../lib/i18n'
  import { get, post } from '../lib/api'
  import { alert, confirm, prompt, showError } from '../lib/dialogs.svelte'
  import { bytes, percent } from '../lib/format'
  import { session } from '../lib/session.svelte'
  import { freeFolder, job as run, setErasing } from '../lib/storage'
  import type { Device, Overview, Pool, RaidArray } from '../lib/types'
  import { open } from '../lib/wm.svelte'
  import Icon from '../ui/Icon.svelte'
  let { go, menu }: { go: (path: string) => void; menu: (e: MouseEvent, path: string) => void } = $props()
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
    await run(path, body, t`Disks`)
    await load()
  }
  async function unmount(d: Device) {
    const where = d.mounts[0] ?? t`its folder`
    if (await confirm(t`Unmount ${d.path} from ${where}?\n\nIts files stay on the disk, but apps using ${where} will lose access. It will no longer be mounted at startup.`, t`Unmount`, t`Unmount`, 'warning')) await job('/disks/unmount', { device: d.path })
  }
  async function removePool(p: Pool) {
    if (await confirm(t`Remove the merged drive ${p.mountpoint}?\n\nNo files are deleted: they stay on the individual disks. Apps using ${p.mountpoint} will lose access, so stop them first.`, t`Remove Merged Drive`, t`Remove`, 'warning')) await job('/disks/pool-remove', { mountpoint: p.mountpoint })
  }
  const wizard = (pool?: Pool) => open('pool', { pool, overview: data, done: load }, pool ? { title: t`Change ${pool.mountpoint}` } : {})
  const share = (path: string) => open('share', { path })
  const erasing = async (on: boolean) => (await setErasing(on), await load())
  const format = (d: Device) => open('format', { device: d, overview: data, folder: freeFolder(data!, 'disk'), done: load }, { title: t`Format ${d.name}` })
  /** Asks for a disk's or array's name before something is erased. */
  async function typed(message: string, title: string, name: string) {
    const got = await prompt(t`${message}\n\nType ${name} to confirm:`, title)
    if (got !== null && got.trim() !== name) await alert(t`That name is not right, so nothing was changed.`, title)
    return got?.trim() === name
  }
  async function forget(d: Device) {
    if (await typed(t`Free ${d.name} for a new use?\n\nIt was part of a RAID array. Anything left of that array on this disk is erased for good.`, t`Free This Disk`, d.name)) await job('/disks/raid-forget', { device: d.path, confirm: d.name })
  }
  async function takeApart(a: RaidArray) {
    if (await typed(t`Take the array ${a.name} apart?\n\nAll files on it are erased for good, and its disks become free.`, t`Take Array Apart`, a.name)) await job('/disks/raid-remove', { device: a.device.path, confirm: a.name })
  }
  async function drop(a: RaidArray, disk: string) {
    if (await confirm(t`Take the failed disk ${disk} out of ${a.name}?\n\nAfterwards it can be unplugged, or erased and tried again.`, t`RAID`, t`Take Out`, 'warning')) await job('/disks/raid-drop', { device: a.device.path, target: disk })
  }
  async function gone(m: string) {
    if (await confirm(t`Forget the disk at ${m}?\n\nUse this if it is gone for good. If you connect it again later, you can mount it like a new one. Its files are not touched.`, t`Forget Disk`, t`Forget`, 'warning')) await job('/disks/forget', { device: m })
  }
  const check = (a: RaidArray) => post('/disks/raid-check', { device: a.device.path }).then(load, (e) => showError(e, t`RAID`))
  const swap = (a: RaidArray, old = '') => open('replace', { overview: data, array: a, old, done: load })
  /** Partitions and volumes at any depth, or the disk itself when it has none. */
  const volumes = (d: Device): Device[] => (d.children.length ? d.children.flatMap(volumes) : [d])
  /** Leaves out the tiny boot partition that never holds files. */
  const shown = (d: Device) => volumes(d).filter((v) => v === d || v.fstype || v.size > 2 ** 24)
</script>

{#snippet meter(used: number, total: number)}
  {const p = $derived(percent(used, total))}
  <div class={['bar', { full: p >= 90 }]} role="meter" aria-label={t`Space used`} aria-valuemin="0" aria-valuemax="100" aria-valuenow={p}><i style:width="{p}%"></i></div>
{/snippet}

{#snippet volume(v: Device, whole: boolean)}
  <div class="volume">
    <div class="row wrap">
      <span class="grow">{whole ? '' : v.name + ': '}{v.label ? `"${v.label}" ` : ''}{v.array ? t`Part of the array ${data?.arrays.find((a) => a.device.path === v.array)?.name ?? v.array}` : v.leftover ? t`Part of an old RAID array` : v.fstype || (whole ? t`Empty disk` : t`No filesystem`)}, {bytes(v.size)}{v.mounts.length ? t` at ${v.mounts[0]}` : ''}{v.pool ? t`, in merged drive ${v.pool}` : ''}</span>
      {#if v.mounts.length}<button onclick={() => go(v.mounts[0]!)} oncontextmenu={(e) => menu(e, v.mounts[0]!)}>{t`Open`}</button>{/if}
      {#if v.locked === 'system disk'}<span class="muted">{t`System`}</span>
      {:else if v.leftover}<button disabled={!data?.erasing} title={data?.erasing ? '' : t`Erasing disks is locked, see below`} onclick={() => forget(v)}>{t`Free this disk...`}</button>
      {:else if v.mounts.length || v.atBoot}{#if v.mounts.length}<button onclick={() => share(v.mounts[0]!)}>{t`Share...`}</button>{/if}<button disabled={!!v.pool} title={v.pool ? t`Take it out of the merged drive first` : ''} onclick={() => unmount(v)}>{t`Unmount...`}</button>
      {:else if v.uuid && !v.locked && !v.array}<button onclick={() => open('mount', { device: v, done: load }, { title: t`Mount ${v.name}` })}>{t`Mount...`}</button>
      {:else if v.locked && !whole && !v.array}<span class="muted">{tr(v.locked)}</span>{/if}
    </div>
    {#if v.total}{@render meter(v.used, v.total)}<div>{t`${bytes(v.free)} free of ${bytes(v.total)}`}</div>{/if}
  </div>
{/snippet}

<div class="computer">
  {#if error}<p><Icon name="error" /> {error}</p><button onclick={load}>{t`Try again`}</button>
  {:else if !data}<p>{t`Looking for disks...`}</p>
  {:else}
    {#if data.warning}<p><Icon name="warning" /> {data.warning}</p>{/if}
    <div class="row head"><b class="grow">{t`Merged drives`}</b>
      {#if data.hasMergerfs}<button onclick={() => wizard()}>{t`New merged drive...`}</button>{/if}<button onclick={() => open('setup', { done: load })}>{t`Setup Wizard...`}</button></div>
    {#if !data.hasMergerfs}
      <div class="tip"><span class="grow">{t`A merged drive shows several disks as one big folder. Each disk keeps its own files and stays readable on its own. It needs mergerfs.`}</span><button onclick={() => job('/tools/mergerfs')}>{t`Install mergerfs`}</button></div>
    {:else if !data.pools.length}<p class="muted">{t`None yet. A merged drive shows several disks as one big folder.`}</p>{/if}
    {#each data.pools as p (p.mountpoint)}
      <section>
        <Icon name="pool" size={32} />
        <div class="grow">
          <div class="row wrap"><b class="grow">{p.mountpoint}</b>
            <button disabled={!p.mounted} onclick={() => go(p.mountpoint)} oncontextmenu={(e) => menu(e, p.mountpoint)}>{t`Open`}</button>
            <button disabled={!p.mounted} onclick={() => share(p.mountpoint)}>{t`Share...`}</button>
            <button disabled={!p.managed || !data.hasMergerfs} title={p.managed ? '' : t`Set up by hand in fstab`} onclick={() => wizard(p)}>{t`Change...`}</button>
            <button onclick={() => removePool(p)}>{t`Remove...`}</button></div>
          {#if p.mounted}{@render meter(p.used, p.total)}<div>{t`${bytes(p.free)} free of ${bytes(p.total)}`}</div>{:else}<div class="bad">{t`Not mounted`}</div>{/if}
          <ul>{#each p.branches as b (b.path)}<li>{b.path}{b.mode === 'RW' ? '' : b.mode === 'RO' ? t` (read-only)` : t` (no new files)`}: {b.mounted ? t`${bytes(b.free)} free of ${bytes(b.total)}` : t`no disk mounted here`}</li>{/each}</ul>
        </div>
      </section>
    {/each}

    <div class="row head"><b class="grow">{t`RAID arrays`}</b>{#if data.hasMdadm}<button onclick={() => open('raid', { overview: data, done: load })}>{t`New array...`}</button>{/if}</div>
    {#if !data.hasMdadm}<div class="tip"><span class="grow">{t`RAID keeps files available when a disk fails, by writing them to several disks at once. It needs mdadm.`}</span><button onclick={() => job('/tools/mdadm')}>{t`Install mdadm`}</button></div>
    {:else if !data.arrays.length}<p class="muted">{t`None.`}</p>{/if}
    {#each data.arrays as a (a.device.path)}
      <section>
        <Icon name="shield" size={32} />
        <div class="grow">
          <div class="row wrap"><span class="grow"><b>{a.name}</b> <span class="muted">{a.level.replace('raid', 'RAID ')}, {bytes(a.device.size)}, {a.device.path}</span></span>
            <button disabled={!!a.busy} title={t`Reads all disks and compares them`} onclick={() => check(a)}>{t`Check`}</button><button disabled={!!a.device.pool} title={a.device.pool ? t`Take it out of the merged drive first` : ''} onclick={() => takeApart(a)}>{t`Take apart...`}</button></div>
          {#if a.active < a.slots}<div class="bad">{t`${a.active} of ${a.slots} disks are working.`} {a.busy ? t`The new disk is being filled.` : t`Replace the failed disk soon.`} {#if !a.busy}<button onclick={() => swap(a)}>{t`Add a disk...`}</button>{/if}</div>{/if}
          {#if a.busy}<div>{t`${a.busy}, ${a.percent}% done`}</div>{@render meter(a.percent, 100)}{/if}
          <ul>{#each a.disks as m (m.path)}<li>{m.path}: {m.state} {#if m.path.startsWith('/dev/')}{#if /faulty/.test(m.state)}<button class="mini" onclick={() => drop(a, m.path)}>{t`Take out...`}</button>{:else if a.active >= a.slots && !a.busy}<button class="mini" onclick={() => swap(a, m.path)}>{t`Replace...`}</button>{/if}{/if}</li>{/each}</ul>
          {@render volume(a.device, true)}
        </div>
      </section>
    {/each}
    {#each data.zfs as z (z.name)}
      <section><Icon name="pool" size={32} /><div class="grow"><b>{z.name}</b> <span class="muted">{t`ZFS pool, ${z.health.toLowerCase()}. Stevedore95 only shows these.`}</span>{@render meter(z.used, z.size)}<div>{t`${bytes(z.free)} free of ${bytes(z.size)}`}</div></div></section>
    {/each}

    <div class="row head"><b class="grow">{t`Physical disks`}</b><button onclick={load}>{t`Refresh`}</button></div>
    {#each data.disks as d (d.path)}
      <section>
        <Icon name="disk" size={32} />
        <div class="grow">
          <div class="row wrap"><span class="grow"><b>{d.model || d.name}</b> <span class="muted">{d.path}, {bytes(d.size)} {d.ssd ? t`SSD` : t`hard disk`}{d.bus ? `, ${d.bus.toUpperCase()}` : ''}</span></span>
            {#if data.hasSmart}<button onclick={() => open('health', { device: d.path }, { title: t`${d.name} Health` })}>{t`Health...`}</button>{/if}
            <button disabled={!!d.locked} title={d.locked ? t`Can't format: ${tr(d.locked)}` : t`Erase the whole disk`} onclick={() => format(d)}>{t`Format...`}</button></div>
          {#each shown(d) as v (v.path)}
            {@render volume(v, v === d)}
          {/each}
        </div>
      </section>
    {:else}<p class="muted">{t`No disks found.`}</p>{/each}
    {#each data.missing as m (m)}
      <section><Icon name="warning" size={32} /><div class="grow row wrap"><span class="grow"><b>{m}</b> <span class="muted">{t`The disk that belongs here isn't connected.`}</span></span><button onclick={() => job('/disks/attach', { device: m })}>{t`Try again`}</button><button onclick={() => gone(m)}>{t`Forget...`}</button></div></section>
    {/each}
    {#if !data.hasSmart}<div class="tip"><span class="grow">{t`Install smartmontools to see disk health and temperature.`}</span><button onclick={() => job('/tools/smartmontools')}>{t`Install`}</button></div>{/if}
    <div class="row head"><b class="grow">{t`Erasing disks`}</b>{#if session.user?.role === 'owner'}<button onclick={() => erasing(!data!.erasing)}>{data.erasing ? t`Lock` : t`Allow...`}</button>{/if}</div>
    <p class="muted">{data.erasing ? t`Allowed for admins. Formatting and RAID ask for the name of the disk before anything is erased.` : session.user?.role === 'owner' ? t`Locked: no disk can be formatted or put into a RAID array.` : t`Locked: no disk can be formatted or put into a RAID array. The owner of this server can allow it.`}</p>
  {/if}
</div>

<style>
  .computer { padding: 8px; }
  .head { margin: 6px 0; padding-bottom: 4px; border-bottom: 1px solid var(--shadow); min-height: 27px; }
  section { display: flex; gap: 10px; padding: 8px 2px; }
  .volume { padding: 5px 0 0; }
  .bar { margin: 4px 0 3px; max-width: 360px; }
  .tip { display: flex; align-items: center; gap: 10px; padding: 8px; background: var(--tip); color: var(--tip-text); border: 1px solid var(--tip-line); margin: 6px 0; }
  .mini { min-width: 0; min-height: 0; padding: 0 6px; }
  .bad { color: #c00000; margin: 3px 0; }
  ul { margin: 4px 0 0; padding-left: 18px; } p { padding: 4px 0; }
</style>
