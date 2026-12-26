<script lang="ts">
  import { post } from '../lib/api'
  import { showError } from '../lib/dialogs.svelte'
  import { bytes } from '../lib/format'
  import { follow } from '../lib/jobs.svelte'
  import type { Device, JobView, Overview, Pool } from '../lib/types'
  import { close, type Win } from '../lib/wm.svelte'
  import Icon from '../ui/Icon.svelte'
  let { win, pool, overview, done }: { win: Win; pool?: Pool; overview: Overview; done: () => void } = $props()

  const flat = (ds: Device[]): Device[] => ds.flatMap((d) => [d, ...flat(d.children)])
  // svelte-ignore state_referenced_locally
  let rows = $state([
    ...(pool?.branches ?? []).map((b) => ({ path: b.path, mode: b.mode, use: true, info: b.mounted ? `${bytes(b.free)} free of ${bytes(b.total)}` : 'no disk mounted here' })),
    ...flat(overview.disks)
      .filter((d) => d.mounts.length && d.locked !== 'system disk' && !d.pool)
      .map((d) => ({ path: d.mounts[0]!, mode: 'RW', use: !pool, info: `${bytes(d.free)} free of ${bytes(d.total)}` })),
  ])
  let step = $state(0)
  let extra = $state('')
  // svelte-ignore state_referenced_locally
  let mountpoint = $state(pool?.mountpoint ?? '/mnt/storage')
  // svelte-ignore state_referenced_locally
  let policy = $state(pool?.policy || 'mfs')
  // svelte-ignore state_referenced_locally
  let minFree = $state(pool?.minFree || '20G')
  const chosen = $derived(rows.filter((r) => r.use))
  const dropped = $derived(pool?.branches.filter((b) => !chosen.some((c) => c.path === b.path)) ?? [])
  const policies = [
    ['mfs', 'Most free space', 'Each new file goes to the disk with the most room. Fills disks evenly.'],
    ['pfrd', 'Random, favouring empty disks', 'Spreads new files over all disks, more often onto emptier ones.'],
    ['mspmfs', 'Keep folders together', 'New files join the disk that already has their folder while it has room. Good for TV series.'],
    ['ff', 'Fill in order', 'Uses the first disk until it reaches the minimum free space, then the next.'],
  ]
  function addFolder() {
    const p = extra.trim().replace(/\/+$/, '')
    if (p && !rows.some((r) => r.path === p)) rows.push({ path: p, mode: 'RW', use: true, info: 'folder' })
    extra = ''
  }
  async function finish() {
    try {
      const job = await post<JobView>(pool ? '/disks/pool-update' : '/disks/pool-create', { mountpoint, policy, minFree, branches: chosen.map(({ path, mode }) => ({ path, mode })) })
      close(win)
      await follow(job)
      done()
    } catch (e) {
      showError(e, 'Storage Pool')
    }
  }
</script>

<div class="wizard">
  <div class="art"><Icon name="pool" size={96} /></div>
  <div class="page">
    {#if step === 0}
      <b class="h">Which disks should be in the pool?</b>
      <p>Files already on these disks stay where they are, and appear together in the pool.</p>
      <div class="sunken disks">
        {#each rows as r (r.path)}
          <div class="row item"><label class="check grow"><input type="checkbox" bind:checked={r.use} /><span><b>{r.path}</b> {r.info}</span></label>
            <select aria-label="Access for {r.path}" bind:value={r.mode} disabled={!r.use}><option value="RW">Read & write</option><option value="NC">No new files</option><option value="RO">Read-only</option></select></div>
        {:else}<p class="muted" style="padding: 8px">No mounted data disks. Close this wizard, then use Format or Mount on a disk first.</p>{/each}
      </div>
      <form class="row" onsubmit={(e) => (e.preventDefault(), addFolder())}><input class="grow" type="text" bind:value={extra} placeholder="Or add another folder, e.g. /srv/archive" aria-label="Another folder" /><button>Add</button></form>
      {#if dropped.length}<p class="note"><Icon name="warning" /> Files on {dropped.map((b) => b.path).join(', ')} will disappear from the pool. They stay on the disk itself; move them first if apps need them.</p>{/if}
    {:else if step === 1}
      <b class="h">Where should new files go?</b>
      <div role="radiogroup" aria-label="Where new files go">
        {#each policies as [id, name, text] (id)}<label class="policy"><input type="radio" value={id} bind:group={policy} /><span><b>{name}</b><br />{text}</span></label>{/each}
        {#if !policies.some((p) => p[0] === policy)}<label class="policy"><input type="radio" checked /><span><b>Current setting: {policy}</b></span></label>{/if}
      </div>
      <div class="row"><label for="mf{win.id}">Leave at least</label><input id="mf{win.id}" type="text" bind:value={minFree} style="width: 60px" /> free on each disk</div>
    {:else}
      <b class="h">{pool ? 'Ready to change the pool' : 'Where should the pool appear?'}</b>
      <div class="form"><label for="mp{win.id}">Folder:</label><input id="mp{win.id}" type="text" bind:value={mountpoint} disabled={!!pool} /></div>
      <p style="margin-top: 12px">Disks: {chosen.map((r) => r.path).join(', ')}</p>
      <p class="note">A pool is not a backup. If a disk fails, you lose the files that were on that disk; the others are fine.</p>
      <p class="muted">The pool is added to /etc/fstab so it returns at every startup. The previous file is kept as /etc/fstab.bak.</p>
    {/if}
  </div>
</div>
<hr />
<div class="row end" style="padding: 6px 10px 8px">
  <button disabled={step === 0} onclick={() => step--}>&lt; Back</button>
  {#if step < 2}<button class="default" disabled={!chosen.length} onclick={() => step++}>Next &gt;</button>{:else}<button class="default" onclick={finish}>Finish</button>{/if}
  <button onclick={() => close(win)}>Cancel</button>
</div>

<style>
  .wizard { flex: 1; min-height: 0; display: flex; gap: 14px; padding: 12px; }
  .art { width: 120px; flex: none; background: #008080; box-shadow: var(--sunken); display: grid; place-items: center; }
  .page { flex: 1; min-width: 0; overflow: auto; display: flex; flex-direction: column; gap: 8px; }
  .page p { margin: 0; } .h { font-size: 11px; }
  .disks { flex: 1; min-height: 90px; overflow: auto; padding: 4px; } .item { padding: 2px; }
  .policy { display: flex; gap: 8px; padding: 5px 0; align-items: flex-start; }
  .note { padding: 6px; background: var(--tip); border: 1px solid #000; }
  @media (max-width: 480px) { .art { display: none; } }
</style>
