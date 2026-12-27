<script lang="ts">
  // SnapRAID: one or more disks that can bring back the files of a failed one.
  import { api, get, put } from '../lib/api'
  import { choose, confirm, showError } from '../lib/dialogs.svelte'
  import { bytes, date } from '../lib/format'
  import { poll } from '../lib/state.svelte'
  import { dataDisks, job, never, outcome, when } from '../lib/storage'
  import type { Changes, Overview, Parity, Schedule } from '../lib/types'
  import { open } from '../lib/wm.svelte'
  import Icon from '../ui/Icon.svelte'
  import ScheduleInput from '../ui/ScheduleInput.svelte'
  let o = $state<Overview | null>(null)
  let editing = $state(false)
  let changes = $state<Changes | null>(null)
  let looking = $state(false)
  let role = $state<Record<string, string>>({})
  let schedule = $state<Schedule>({ every: 'day', hour: 4, minute: 0, weekday: 0, day: 1 })
  let maxGone = $state(50)
  let scrub = $state(true)
  let busy = $state(false)

  const load = async () => void (o = await get<Overview>('/disks'))
  $effect(() => poll(load, 8000))
  const p = $derived(o?.parity)
  const members = $derived(p ? [...p.data.map((d) => ({ ...d, kind: 'Files' })), ...p.parity.map((d) => ({ ...d, kind: 'Protection' }))] : [])
  const disks = $derived(o ? dataDisks(o) : [])
  const volume = (path: string) => disks.find((d) => d.mounts.includes(path))
  const lost = $derived(members.filter((m) => !volume(m.path)))
  const half = $derived(members.filter((m) => m.was))
  const running = $derived(p?.sync.status === 'running' || p?.scrubbed.status === 'running')

  function edit() {
    role = Object.fromEntries(disks.map((d) => [d.mounts[0]!, p?.data.some((x) => x.path === d.mounts[0]) ? 'data' : p?.parity.some((x) => x.path === d.mounts[0]) ? 'parity' : '']))
    if (p) {
      schedule = $state.snapshot(p.schedule)
      maxGone = p.maxGone
      scrub = p.scrub
    }
    editing = true
  }
  const pick = (r: string) => Object.keys(role).filter((x) => role[x] === r)
  async function save() {
    busy = true
    const named = (r: string, old: { name: string; path: string }[] = []) => pick(r).map((path) => ({ path, name: old.find((x) => x.path === path)?.name ?? '' }))
    try {
      await put<Parity>('/parity', { data: named('data', p?.data), parity: named('parity', p?.parity), schedule, maxGone, scrub })
      editing = false
      changes = null
      if (await confirm('The protection is set up. It starts working after the first update, which reads every file on the disks and can take many hours.\n\nStart it now?', 'Disk Protection', 'Yes')) await act('sync', { force: false })
    } catch (e) {
      showError(e, 'Disk Protection')
    }
    busy = false
    await load().catch(showError)
  }
  const act = async (op: string, body: object = {}) => {
    const done = job('/parity/' + op, body, 'Disk Protection')
    setTimeout(() => load().catch(() => {}), 1000)
    await done
    changes = null
    await load().catch(showError)
  }
  async function look() {
    looking = true
    await get<Changes>('/parity/changes').then((c) => (changes = c), (e) => showError(e, 'Disk Protection'))
    looking = false
  }
  async function force() {
    const c = await choose('Many files were deleted or changed since the last update, so it stopped to be safe.\n\nIf you did that yourself, update anyway. If not, bring the files back first: after an update that is no longer possible.', 'Disk Protection', ['Update Anyway', 'Bring Files Back', 'Cancel'], 'warning')
    if (c === 'Update Anyway') await act('sync', { force: true })
    if (c === 'Bring Files Back') await act('undelete')
  }
  async function undelete() {
    if (await confirm('Bring back files that were deleted since the last update?\n\nThis only works for files whose place on the other disks hasn\'t changed since. If files were deleted on more than one disk, some may be lost. For full protection against deleting, use a backup.', 'Disk Protection', 'Bring Back')) await act('undelete')
  }
  async function off() {
    if (!(await confirm('Turn the protection off?\n\nNo files on your disks are touched, but if a disk fails, its files are lost.', 'Disk Protection', 'Turn Off', 'warning'))) return
    await api('DELETE', '/parity').catch((e) => showError(e, 'Disk Protection'))
    await load().catch(showError)
  }
  const replace = (m: { name: string; path: string }[]) => open('replace', { overview: o, lost: m, done: () => load().catch(showError) })
</script>

<div class="body col">
  {#if !o}<p>Loading...</p>
  {:else if !o.hasSnapraid}
    <p>With SnapRAID, one extra disk can bring back the files of any other disk that fails. The disks keep their normal files, can have different sizes, and work with a merged drive.</p>
    <p>It suits films, music, photos and other files that rarely change. Protection is updated on a schedule, so files added after the last update aren't covered yet.</p>
    <div><button onclick={async () => (await job('/tools/snapraid'), await load())}>Install SnapRAID</button></div>
  {:else if editing}
    <span>Choose what each disk does. The protection disk has to be at least as big as the biggest disk with files.</span>
    <div class="sunken grow list-box"><table class="list"><thead><tr><th>Disk</th><th>Size</th><th>Used for</th></tr></thead><tbody>
      {#each disks as d (d.path)}<tr><td>{d.mounts[0]}{d.pool ? ` (in ${d.pool})` : ''}</td><td>{bytes(d.total)}</td><td><select bind:value={role[d.mounts[0]!]} aria-label="Use of {d.mounts[0]}"><option value="">Not included</option><option value="data">Files</option><option value="parity" disabled={!!d.pool}>Protection</option></select></td></tr>{/each}
    </tbody></table>{#if !disks.length}<p class="none muted">No mounted disks. The Storage Setup Wizard can set up empty ones.</p>{/if}</div>
    <div class="row wrap">Update: <ScheduleInput bind:value={schedule} hourly={false} /></div>
    <div class="row wrap">Stop for safety if more than <input type="number" min="1" max="1000000" bind:value={maxGone} aria-label="Deleted files" style="width: 70px" /> files were deleted </div>
    <label class="check"><input type="checkbox" bind:checked={scrub} />Check a part of the disks for damage every week</label>
    <div class="row end"><button class="default" disabled={busy || !pick('data').length || !pick('parity').length} onclick={save}>OK</button><button onclick={() => (editing = false)}>Cancel</button></div>
  {:else if !p}
    <p>No protection is set up. One extra disk can bring back the files of any other disk that fails.</p>
    <div class="row wrap"><button onclick={edit} disabled={disks.length < 2}>Set up with these disks...</button><button onclick={() => open('setup')}>Storage Setup Wizard...</button></div>
    {#if disks.length < 2}<p class="muted">This needs at least two disks with a folder on the server, besides the system disk.</p>{/if}
  {:else}
    {#if lost.length}<div class="tip"><Icon name="error" size={32} /><span class="grow">{lost.map((m) => m.path).join(' and ')} {lost.length > 1 ? 'are' : 'is'} missing. If the disk only came loose, connect it and restart the server. If it failed, put its files on a new one.</span><button onclick={() => replace(lost)}>Replace...</button></div>
    {:else if half.length}<div class="tip"><Icon name="warning" size={32} /><span class="grow">{half.map((m) => m.path).join(' and ')} {half.length > 1 ? "aren't" : "isn't"} completely filled yet. If the job no longer runs, continue it.</span><button onclick={() => act('rebuild', { disks: half.map(({ name, path }) => ({ name, path })) })}>Continue</button></div>
    {:else if p.damaged}<div class="tip"><Icon name="error" size={32} /><span class="grow">The last check found damaged files. They can be repaired from the protection.</span><button disabled={running} onclick={() => act('repair')}>Repair</button></div>
    {:else if p.sync.status === 'blocked'}<div class="tip"><Icon name="warning" size={32} /><span class="grow">{p.sync.message}</span><button disabled={running} onclick={force}>Decide...</button></div>
    {:else if never(p.success)}<div class="tip"><Icon name="warning" size={32} /><span class="grow">{running ? 'The first update is running. The files are protected once it is done.' : 'Nothing is protected yet: the first update has to finish.'}</span></div>{/if}
    <div class="sunken list-box"><table class="list"><thead><tr><th>Disk</th><th>Used for</th><th>Space</th><th></th></tr></thead><tbody>
      {#each members as m (m.name)}{const v = $derived(volume(m.path))}<tr><td>{m.path}</td><td>{m.kind}</td><td>{v ? `${bytes(v.free)} free of ${bytes(v.total)}` : 'Missing'}</td><td><button class="mini" disabled={running} onclick={() => replace([m])}>Replace...</button></td></tr>{/each}
    </tbody></table></div>
    <div class="form selectable"><span>Protected up to:</span><span>{never(p.success) ? 'not yet' : date(p.success)}</span><span>Last update:</span><span>{outcome(p.sync)}</span><span>Last check:</span><span>{outcome(p.scrubbed)}</span><span>Updates:</span><span>{when(p.schedule)}</span>
      {#if changes}<span>Since then:</span><span>{changes.added + changes.copied} new, {changes.updated} changed, {changes.removed} deleted, {changes.moved} moved</span>{/if}</div>
    <span class="grow"></span>
    <p class="muted">This is not a backup. Files added or changed since the last update aren't protected, and one protection disk covers one failed disk.</p>
    <div class="row wrap"><button disabled={running} onclick={() => act('sync', { force: false })}>Update now</button><button disabled={running} onclick={() => act('check')} title="Reads everything to find damaged files">Check all</button><button disabled={running || looking} onclick={look}>{looking ? 'Looking...' : "What's new"}</button><button disabled={running || never(p.success)} onclick={undelete}>Undelete...</button>
      <span class="grow"></span><button disabled={running} onclick={edit}>Change...</button><button disabled={running} onclick={off}>Turn off...</button></div>
  {/if}
</div>

<style>
  .body { gap: 8px; } p { margin: 0; } .list-box { overflow: auto; padding: 2px; min-height: 60px; } .none { padding: 8px; } .form { gap: 4px 10px; }
  .tip { display: flex; align-items: center; gap: 10px; padding: 8px; background: var(--tip); border: 1px solid #000; } .mini { min-width: 0; min-height: 0; padding: 1px 6px; }
</style>
