<script lang="ts">
  import { t } from '../lib/i18n'
  import Rich, { SLOT } from '../ui/Rich.svelte'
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
    ...(pool?.branches ?? []).map((b) => ({ path: b.path, mode: b.mode, use: true, info: b.mounted ? t`${bytes(b.free)} free of ${bytes(b.total)}` : t`no disk mounted here` })),
    ...dataDisks(overview)
      .filter((d) => !d.pool)
      .map((d) => ({ path: d.mounts[0]!, mode: t`RW`, use: !pool, info: t`${bytes(d.free)} free of ${bytes(d.total)}` })),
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
    ['mfs', t`Most free space`, t`Each new file goes to the disk with the most room. Fills disks evenly.`],
    ['pfrd', t`Random, favouring empty disks`, t`Spreads new files over all disks, more often onto emptier ones.`],
    ['mspmfs', t`Keep folders together`, t`New files join the disk that already has their folder while it has room. Good for TV series.`],
    ['ff', t`Fill in order`, t`Uses the first disk until it reaches the minimum free space, then the next.`],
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
    rows.push({ path: p, mode: t`RW`, use: true, info: disk ? t`on ${disk.name}, ${bytes(disk.free)} free of ${bytes(disk.total)}` : 'folder' })
  }
  let clashes = $state<Clashes | null>(null)
  async function next() {
    step++
    if (step !== 2) return
    clashes = null
    await post<Clashes>('/disks/pool-check', body()).then((c) => (clashes = c), (e) => (step--, showError(e, t`Merged Drive`)))
  }
  const body = () => ({ mountpoint, policy, minFree, branches: chosen.map(({ path, mode }) => ({ path, mode })) })
  async function finish() {
    close(win)
    await job(pool ? '/disks/pool-update' : '/disks/pool-create', body(), t`Merged Drive`)
    done()
  }
</script>

<div class="wizard">
  <div class="art"><Icon name="pool" size={96} /></div>
  <div class="page">
    {#if step === 0}
      <b class="h">{t`What should be merged?`}</b>
      <p>{t`Files already there stay where they are, and appear together in the merged drive. To merge only a folder of each disk, add those folders instead.`}</p>
      <div class="sunken disks">
        {#each rows as r (r.path)}
          <div class="row item"><label class="check grow"><input type="checkbox" bind:checked={r.use} /><span><b>{r.path}</b> {r.info}</span></label>
            <select aria-label={t`Access for ${r.path}`} bind:value={r.mode} disabled={!r.use}><option value="RW">{t`Read & write`}</option><option value="NC">{t`No new files`}</option><option value="RO">{t`Read-only`}</option></select></div>
        {:else}<p class="muted" style="padding: 8px">{t`No mounted data disks. Close this window and mount or format a disk first.`}</p>{/each}
      </div>
      <form class="row" onsubmit={(e) => (e.preventDefault(), addFolder())}><input class="grow" type="text" bind:value={extra} placeholder={t`Or a folder, such as /mnt/disk1/Films`} aria-label={t`Another folder`} /><button>{t`Add`}</button><button type="button" onclick={() => browse(addFolder)}>{t`Browse...`}</button></form>
      {#if dropped.length}<p class="note"><Icon name="warning" /> {t`Files on ${dropped.map((b) => b.path).join(', ')} will disappear from the merged drive. They stay on the disk itself; move them first if apps need them.`}</p>{/if}
    {:else if step === 1}
      <b class="h">{t`Where should new files go?`}</b>
      <div role="radiogroup" aria-label={t`Where new files go`}>
        {#each policies as [id, name, text] (id)}<label class="policy"><input type="radio" value={id} bind:group={policy} /><span><b>{name}</b><br />{text}</span></label>{/each}
        {#if !policies.some((p) => p[0] === policy)}<label class="policy"><input type="radio" checked /><span><b>{t`Current setting: ${policy}`}</b></span></label>{/if}
      </div>
      <div class="row"><Rich text={t`Leave at least ${SLOT} free on each disk`}><input type="text" aria-label={t`Free space to leave`} bind:value={minFree} style="width: 60px" /></Rich></div>
    {:else}
      <b class="h">{pool ? t`Ready to change the merged drive` : t`Where should the merged drive appear?`}</b>
      <div class="form"><label for="mp{win.id}">{t`Folder:`}</label><input id="mp{win.id}" type="text" bind:value={mountpoint} disabled={!!pool} /></div>
      <p style="margin-top: 12px">{t`Joins ${chosen.map((r) => r.path).join(', ')}.`}</p>
      {#if !clashes}<p class="muted">{t`Comparing the files on them...`}</p>
      {:else}
        {#if clashes.shared.length}<p class="note"><Icon name="warning" /> {t`On the same disk as another folder in the list: ${clashes.shared.join(', ')}. The free space of that disk is counted twice.`}</p>{/if}
        {#if clashes.same}<p class="note"><Icon name="warning" /> {t`Files in the same place on more than one disk: ${clashes.same}, for example ${clashes.examples.join(', ')}. The merged drive shows only the first of them. Nothing is deleted.`}</p>
        {:else}<p>{clashes.partial ? t`${clashes.files} files checked (there are more). None of them hide each other.` : t`${clashes.files} files checked. None of them hide each other.`}</p>{/if}
      {/if}
      <p class="note">{t`This is not a backup. If a disk fails, you lose the files that were on that disk; the others are fine.`}</p>
      <p class="muted">{t`It is added to /etc/fstab so it returns at every startup. The previous file is kept as /etc/fstab.bak.`}</p>
    {/if}
  </div>
</div>
<hr />
<div class="row end" style="padding: 6px 10px 8px">
  <button disabled={step === 0} onclick={() => step--}>{t`< Back`}</button>
  {#if step < 2}<button class="default" disabled={!chosen.length} onclick={next}>{t`Next >`}</button>{:else}<button class="default" disabled={!clashes} onclick={finish}>{t`Finish`}</button>{/if}
  <button onclick={() => close(win)}>{t`Cancel`}</button>
</div>

<style>
  .wizard { flex: 1; min-height: 0; display: flex; gap: 14px; padding: 12px; }
  .art { width: 120px; flex: none; background: var(--art); box-shadow: var(--sunken); display: grid; place-items: center; }
  .page { flex: 1; min-width: 0; overflow: auto; display: flex; flex-direction: column; gap: 8px; }
  .page p { margin: 0; } .h { font-size: 11px; }
  .disks { flex: 1; min-height: 90px; overflow: auto; padding: 4px; } .item { padding: 2px; }
  .policy { display: flex; gap: 8px; padding: 5px 0; align-items: flex-start; }
  .note { padding: 6px; background: var(--tip); color: var(--tip-text); border: 1px solid var(--tip-line); }
  :global(.w480) .art { display: none; }
</style>
