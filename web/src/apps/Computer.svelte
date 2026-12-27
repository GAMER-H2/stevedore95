<script lang="ts">
  // "My Computer": physical disks and mergerfs pools.
  import { get, post } from '../lib/api'
  import { confirm, showError } from '../lib/dialogs.svelte'
  import { bytes, percent } from '../lib/format'
  import { follow } from '../lib/jobs.svelte'
  import type { Device, JobView, Overview, Pool } from '../lib/types'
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
    try {
      await follow(await post<JobView>(path, body))
    } catch (e) {
      showError(e, 'Disks')
    }
    await load()
  }
  async function unmount(d: Device) {
    const where = d.mounts[0] ?? 'its folder'
    if (await confirm(`Unmount ${d.path} from ${where}?\n\nIts files stay on the disk, but apps using ${where} will lose access. It will no longer be mounted at startup.`, 'Unmount', 'Unmount', 'warning')) await job('/disks/unmount', { device: d.path })
  }
  async function removePool(p: Pool) {
    if (await confirm(`Remove the pool ${p.mountpoint}?\n\nNo files are deleted: they stay on the individual disks. Apps using ${p.mountpoint} will lose access, so stop them first.`, 'Remove Pool', 'Remove', 'warning')) await job('/disks/pool-remove', { mountpoint: p.mountpoint })
  }
  const wizard = (pool?: Pool) => open('pool', { pool, overview: data, done: load }, pool ? { title: `Change ${pool.mountpoint}` } : {})
  /** Partitions and volumes at any depth, or the disk itself when it has none. */
  const volumes = (d: Device): Device[] => (d.children.length ? d.children.flatMap(volumes) : [d])
  /** Leaves out the tiny boot partition that never holds files. */
  const shown = (d: Device) => volumes(d).filter((v) => v === d || v.fstype || v.size > 2 ** 24)
</script>

{#snippet meter(used: number, total: number)}
  {const p = $derived(percent(used, total))}
  <div class={['bar', { full: p >= 90 }]} role="meter" aria-label="Space used" aria-valuemin="0" aria-valuemax="100" aria-valuenow={p}><i style:width="{p}%"></i></div>
{/snippet}

<div class="computer">
  {#if error}<p><Icon name="error" /> {error}</p><button onclick={load}>Try again</button>
  {:else if !data}<p>Looking for disks...</p>
  {:else}
    {#if data.warning}<p><Icon name="warning" /> {data.warning}</p>{/if}
    {#if data.canChange || data.pools.length}<div class="row head"><b class="grow">Storage pools</b>
      {#if data.canChange && data.hasMergerfs}<button onclick={() => wizard()}>New pool...</button>{/if}</div>{/if}
    {#if data.canChange && !data.hasMergerfs}
      <div class="tip"><span class="grow">mergerfs joins several disks into one big folder. Each disk keeps its own files and stays readable on its own.</span><button onclick={() => job('/tools/mergerfs')}>Install mergerfs</button></div>
    {:else if data.canChange && !data.pools.length}<p class="muted">No pools yet. A pool shows several disks as one big folder.</p>{/if}
    {#each data.pools as p (p.mountpoint)}
      <section>
        <Icon name="pool" size={32} />
        <div class="grow">
          <div class="row wrap"><b class="grow">{p.mountpoint}</b>
            <button disabled={!p.mounted} onclick={() => go(p.mountpoint)}>Open</button>
            {#if data.canChange}<button disabled={!p.managed || !data.hasMergerfs} title={p.managed ? '' : 'Set up by hand in fstab'} onclick={() => wizard(p)}>Change...</button>
            <button onclick={() => removePool(p)}>Remove...</button>{/if}</div>
          {#if p.mounted}{@render meter(p.used, p.total)}<div>{bytes(p.free)} free of {bytes(p.total)}</div>{:else}<div class="bad">Not mounted</div>{/if}
          <ul>{#each p.branches as b (b.path)}<li>{b.path}{b.mode === 'RW' ? '' : b.mode === 'RO' ? ' (read-only)' : ' (no new files)'}: {b.mounted ? `${bytes(b.free)} free of ${bytes(b.total)}` : 'no disk mounted here'}</li>{/each}</ul>
        </div>
      </section>
    {/each}

    <div class="row head"><b class="grow">Physical disks</b><button onclick={load}>Refresh</button></div>
    {#each data.disks as d (d.path)}
      <section>
        <Icon name="disk" size={32} />
        <div class="grow">
          <div class="row wrap"><span class="grow"><b>{d.model || d.name}</b> <span class="muted">{d.path}, {bytes(d.size)} {d.ssd ? 'SSD' : 'hard disk'}{d.bus ? `, ${d.bus.toUpperCase()}` : ''}</span></span>
            {#if data.hasSmart}<button onclick={() => open('health', { device: d.path }, { title: `${d.name} Health` })}>Health...</button>{/if}
            {#if data.canChange}<button disabled={!!d.locked} title={d.locked ? `Can't format: ${d.locked}` : 'Erase the whole disk'} onclick={() => open('format', { device: d, done: load }, { title: `Format ${d.name}` })}>Format...</button>{/if}</div>
          {#each shown(d) as v (v.path)}
            <div class="volume">
              <div class="row wrap">
                <span class="grow">{v === d ? '' : v.name + ': '}{v.label ? `"${v.label}" ` : ''}{v.fstype || (v === d ? 'Empty disk' : 'No filesystem')}, {bytes(v.size)}{v.mounts.length ? ` at ${v.mounts[0]}` : ''}{v.pool ? `, in pool ${v.pool}` : ''}</span>
                {#if v.mounts.length}<button onclick={() => go(v.mounts[0]!)}>Open</button>{/if}
                {#if v.locked === 'system disk'}<span class="muted">System</span>
                {:else if !data.canChange}{#if !v.mounts.length && v.fstype}<span class="muted">Not mounted</span>{/if}
                {:else if v.mounts.length || v.atBoot}<button disabled={!!v.pool} title={v.pool ? 'Take it out of the pool first' : ''} onclick={() => unmount(v)}>Unmount...</button>
                {:else if v.uuid && !v.locked}<button onclick={() => open('mount', { device: v, done: load }, { title: `Mount ${v.name}` })}>Mount...</button>
                {:else if v.locked && v !== d}<span class="muted">{v.locked}</span>{/if}
              </div>
              {#if v.total}{@render meter(v.used, v.total)}<div>{bytes(v.free)} free of {bytes(v.total)}</div>{/if}
            </div>
          {/each}
        </div>
      </section>
    {:else}<p class="muted">No disks found.</p>{/each}
    {#if !data.hasSmart}<div class="tip"><span class="grow">Install smartmontools to see disk health and temperature.</span><button onclick={() => job('/tools/smartmontools')}>Install</button></div>{/if}
  {/if}
</div>

<style>
  .computer { padding: 8px; }
  .head { margin: 6px 0; padding-bottom: 4px; border-bottom: 1px solid var(--shadow); min-height: 27px; }
  section { display: flex; gap: 10px; padding: 8px 2px; }
  .volume { padding: 5px 0 0; }
  .bar { margin: 4px 0 3px; max-width: 360px; }
  .tip { display: flex; align-items: center; gap: 10px; padding: 8px; background: var(--tip); border: 1px solid #000; margin: 6px 0; }
  .bad { color: #c00000; margin: 3px 0; }
  ul { margin: 4px 0 0; padding-left: 18px; } p { padding: 4px 0; }
</style>
