<script lang="ts">
  import { post } from '../lib/api'
  import { showError } from '../lib/dialogs.svelte'
  import { bytes } from '../lib/format'
  import { browse, dataDisks, job } from '../lib/storage'
  import type { Clashes, Overview, Pool } from '../lib/types'
  import { close, type Win } from '../lib/wm.svelte'
  import Icon from '../ui/Icon.svelte'
  let { win, pool, overview, done }: { win: Win; pool?: Pool; overview: Overview; done: () => void } = $props()

  // svelte-ignore state_referenced_locally
  let rows = $state([
    ...(pool?.branches ?? []).map((b) => ({ path: b.path, mode: b.mode, use: true, info: b.mounted ? `${bytes(b.free)} free of ${bytes(b.total)}` : 'no disk mounted here' })),
    ...dataDisks(overview)
      .filter((d) => !d.pool)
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
  const under = (a: string, b: string) => a === b || a.startsWith(b === '/' ? b : b + '/')
  function addFolder(path = extra) {
    const p = path.trim().replace(/(.)\/+$/, '$1')
    extra = ''
    if (!p || p === '/') return
    const known = rows.find((r) => r.path === p)
    if (known) return void (known.use = true)
    // A folder and the disk it is on can't both be in there.
    for (const r of rows) if (under(p, r.path) || under(r.path, p)) r.use = false
    const disk = dataDisks(overview).find((d) => under(p, d.mounts[0]!))
    rows.push({ path: p, mode: 'RW', use: true, info: disk ? `on ${disk.name}, ${bytes(disk.free)} free of ${bytes(disk.total)}` : 'folder' })
  }
  let clashes = $state<Clashes | null>(null)
  async function next() {
    step++
    if (step !== 2) return
    clashes = null
    await post<Clashes>('/disks/pool-check', body()).then((c) => (clashes = c), (e) => (step--, showError(e, 'Merged Drive')))
  }
  const body = () => ({ mountpoint, policy, minFree, branches: chosen.map(({ path, mode }) => ({ path, mode })) })
  async function finish() {
    close(win)
    await job(pool ? '/disks/pool-update' : '/disks/pool-create', body(), 'Merged Drive')
    done()
  }
</script>

<div class="wizard">
  <div class="art"><Icon name="pool" size={96} /></div>
  <div class="page">
    {#if step === 0}
      <b class="h">What should be merged?</b>
      <p>Files already there stay where they are, and appear together in the merged drive. To merge only a folder of each disk, add those folders instead.</p>
      <div class="sunken disks">
        {#each rows as r (r.path)}
          <div class="row item"><label class="check grow"><input type="checkbox" bind:checked={r.use} /><span><b>{r.path}</b> {r.info}</span></label>
            <select aria-label="Access for {r.path}" bind:value={r.mode} disabled={!r.use}><option value="RW">Read & write</option><option value="NC">No new files</option><option value="RO">Read-only</option></select></div>
        {:else}<p class="muted" style="padding: 8px">No mounted data disks. Close this window and mount or format a disk first.</p>{/each}
      </div>
      <form class="row" onsubmit={(e) => (e.preventDefault(), addFolder())}><input class="grow" type="text" bind:value={extra} placeholder="Or a folder, such as /mnt/disk1/Films" aria-label="Another folder" /><button>Add</button><button type="button" onclick={() => browse(addFolder)}>Browse...</button></form>
      {#if dropped.length}<p class="note"><Icon name="warning" /> Files on {dropped.map((b) => b.path).join(', ')} will disappear from the merged drive. They stay on the disk itself; move them first if apps need them.</p>{/if}
    {:else if step === 1}
      <b class="h">Where should new files go?</b>
      <div role="radiogroup" aria-label="Where new files go">
        {#each policies as [id, name, text] (id)}<label class="policy"><input type="radio" value={id} bind:group={policy} /><span><b>{name}</b><br />{text}</span></label>{/each}
        {#if !policies.some((p) => p[0] === policy)}<label class="policy"><input type="radio" checked /><span><b>Current setting: {policy}</b></span></label>{/if}
      </div>
      <div class="row"><label for="mf{win.id}">Leave at least</label><input id="mf{win.id}" type="text" bind:value={minFree} style="width: 60px" /> free on each disk</div>
    {:else}
      <b class="h">{pool ? 'Ready to change the merged drive' : 'Where should the merged drive appear?'}</b>
      <div class="form"><label for="mp{win.id}">Folder:</label><input id="mp{win.id}" type="text" bind:value={mountpoint} disabled={!!pool} /></div>
      <p style="margin-top: 12px">Joins {chosen.map((r) => r.path).join(', ')}.</p>
      {#if !clashes}<p class="muted">Comparing the files on them...</p>
      {:else}
        {#if clashes.shared.length}<p class="note"><Icon name="warning" /> {clashes.shared.join(', ')} {clashes.shared.length > 1 ? 'are' : 'is'} on the same disk as another folder in the list, so the free space of that disk is counted twice.</p>{/if}
        {#if clashes.same}<p class="note"><Icon name="warning" /> {clashes.same} {clashes.same === 1 ? 'file is' : 'files are'} in the same place on more than one disk, for example {clashes.examples.join(', ')}. The merged drive shows only the first of them. Nothing is deleted.</p>
        {:else}<p>{clashes.files} files checked{clashes.partial ? ' (there are more)' : ''}. None of them hide each other.</p>{/if}
      {/if}
      <p class="note">This is not a backup. If a disk fails, you lose the files that were on that disk; the others are fine.</p>
      <p class="muted">It is added to /etc/fstab so it returns at every startup. The previous file is kept as /etc/fstab.bak.</p>
    {/if}
  </div>
</div>
<hr />
<div class="row end" style="padding: 6px 10px 8px">
  <button disabled={step === 0} onclick={() => step--}>&lt; Back</button>
  {#if step < 2}<button class="default" disabled={!chosen.length} onclick={next}>Next &gt;</button>{:else}<button class="default" disabled={!clashes} onclick={finish}>Finish</button>{/if}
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
