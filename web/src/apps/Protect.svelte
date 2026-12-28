<script lang="ts">
  // SnapRAID: one or more disks that can bring back the files of a failed one.
  import { every, t, tr } from '../lib/i18n'
  import Rich, { SLOT } from '../ui/Rich.svelte'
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
  const members = $derived(p ? [...p.data.map((d) => ({ ...d, kind: t`Files` })), ...p.parity.map((d) => ({ ...d, kind: t`Protection` }))] : [])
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
      if (await confirm(t`The protection is set up. It starts working after the first update, which reads every file on the disks and can take many hours.\n\nStart it now?`, t`Disk Protection`, t`Yes`)) await act('sync', { force: false })
    } catch (e) {
      showError(e, t`Disk Protection`)
    }
    busy = false
    await load().catch(showError)
  }
  const act = async (op: string, body: object = {}) => {
    const done = job('/parity/' + op, body, t`Disk Protection`)
    setTimeout(() => load().catch(() => {}), 1000)
    await done
    changes = null
    await load().catch(showError)
  }
  async function look() {
    looking = true
    await get<Changes>('/parity/changes').then((c) => (changes = c), (e) => showError(e, t`Disk Protection`))
    looking = false
  }
  async function force() {
    const c = await choose(t`Many files were deleted or changed since the last update, so it stopped to be safe.\n\nIf you did that yourself, update anyway. If not, bring the files back first: after an update that is no longer possible.`, t`Disk Protection`, [t`Update Anyway`, t`Bring Files Back`, t`Cancel`], 'warning')
    if (c === t`Update Anyway`) await act('sync', { force: true })
    if (c === t`Bring Files Back`) await act('undelete')
  }
  async function undelete() {
    if (await confirm(t`Bring back files that were deleted since the last update?\n\nThis only works for files whose place on the other disks hasn't changed since. If files were deleted on more than one disk, some may be lost. For full protection against deleting, use a backup.`, t`Disk Protection`, t`Bring Back`)) await act('undelete')
  }
  async function off() {
    if (!(await confirm(t`Turn the protection off?\n\nNo files on your disks are touched, but if a disk fails, its files are lost.`, t`Disk Protection`, t`Turn Off`, 'warning'))) return
    await api('DELETE', '/parity').catch((e) => showError(e, t`Disk Protection`))
    await load().catch(showError)
  }
  const replace = (m: { name: string; path: string }[]) => open('replace', { overview: o, lost: m, done: () => load().catch(showError) })
</script>

<div class="body col">
  {#if !o}<p>{t`Loading...`}</p>
  {:else if !o.hasSnapraid}
    <p>{t`With SnapRAID, one extra disk can bring back the files of any other disk that fails. The disks keep their normal files, can have different sizes, and work with a merged drive.`}</p>
    <p>{t`It suits films, music, photos and other files that rarely change. Protection is updated on a schedule, so files added after the last update aren't covered yet.`}</p>
    <div><button onclick={async () => (await job('/tools/snapraid'), await load())}>{t`Install SnapRAID`}</button></div>
  {:else if editing}
    <span>{t`Choose what each disk does. The protection disk has to be at least as big as the biggest disk with files.`}</span>
    <div class="sunken grow list-box"><table class="list"><thead><tr><th>{t`Disk`}</th><th>{t`Size`}</th><th>{t`Used for`}</th></tr></thead><tbody>
      {#each disks as d (d.path)}<tr><td>{d.mounts[0]}{d.pool ? t` (in ${d.pool})` : ''}</td><td>{bytes(d.total)}</td><td><select bind:value={role[d.mounts[0]!]} aria-label={t`Use of ${d.mounts[0]}`}><option value="">{t`Not included`}</option><option value="data">{t`Files`}</option><option value="parity" disabled={!!d.pool}>{t`Protection`}</option></select></td></tr>{/each}
    </tbody></table>{#if !disks.length}<p class="none muted">{t`No mounted disks. The Storage Setup Wizard can set up empty ones.`}</p>{/if}</div>
    <div class="row wrap">{t`Update:`} <ScheduleInput bind:value={schedule} hourly={false} /></div>
    <div class="row wrap"><Rich text={t`Stop for safety if more than ${SLOT} files were deleted`}><input type="number" min="1" max="1000000" bind:value={maxGone} aria-label={t`Deleted files`} style="width: 70px" /></Rich></div>
    <label class="check"><input type="checkbox" bind:checked={scrub} />{t`Check a part of the disks for damage every week`}</label>
    <div class="row end"><button class="default" disabled={busy || !pick('data').length || !pick('parity').length} onclick={save}>{t`OK`}</button><button onclick={() => (editing = false)}>{t`Cancel`}</button></div>
  {:else if !p}
    <p>{t`No protection is set up. One extra disk can bring back the files of any other disk that fails.`}</p>
    <div class="row wrap"><button onclick={edit} disabled={disks.length < 2}>{t`Set up with these disks...`}</button><button onclick={() => open('setup')}>{t`Storage Setup Wizard...`}</button></div>
    {#if disks.length < 2}<p class="muted">{t`This needs at least two disks with a folder on the server, besides the system disk.`}</p>{/if}
  {:else}
    {#if lost.length}<div class="tip"><Icon name="error" size={32} /><span class="grow">{t`Missing: ${every(lost.map((m) => m.path))}. If the disk only came loose, connect it and restart the server. If it failed, put its files on a new one.`}</span><button onclick={() => replace(lost)}>{t`Replace...`}</button></div>
    {:else if half.length}<div class="tip"><Icon name="warning" size={32} /><span class="grow">{t`Not completely filled yet: ${every(half.map((m) => m.path))}. If the job no longer runs, continue it.`}</span><button onclick={() => act('rebuild', { disks: half.map(({ name, path }) => ({ name, path })) })}>{t`Continue`}</button></div>
    {:else if p.damaged}<div class="tip"><Icon name="error" size={32} /><span class="grow">{t`The last check found damaged files. They can be repaired from the protection.`}</span><button disabled={running} onclick={() => act('repair')}>{t`Repair`}</button></div>
    {:else if p.sync.status === 'blocked'}<div class="tip"><Icon name="warning" size={32} /><span class="grow">{tr(p.sync.message)}</span><button disabled={running} onclick={force}>{t`Decide...`}</button></div>
    {:else if never(p.success)}<div class="tip"><Icon name="warning" size={32} /><span class="grow">{running ? t`The first update is running. The files are protected once it is done.` : t`Nothing is protected yet: the first update has to finish.`}</span></div>{/if}
    <div class="sunken list-box"><table class="list"><thead><tr><th>{t`Disk`}</th><th>{t`Used for`}</th><th>{t`Space`}</th><th></th></tr></thead><tbody>
      {#each members as m (m.name)}{const v = $derived(volume(m.path))}<tr><td>{m.path}</td><td>{m.kind}</td><td>{v ? t`${bytes(v.free)} free of ${bytes(v.total)}` : t`Missing`}</td><td><button class="mini" disabled={running} onclick={() => replace([m])}>{t`Replace...`}</button></td></tr>{/each}
    </tbody></table></div>
    <div class="form selectable"><span>{t`Protected up to:`}</span><span>{never(p.success) ? t`not yet` : date(p.success)}</span><span>{t`Last update:`}</span><span>{outcome(p.sync)}</span><span>{t`Last check:`}</span><span>{outcome(p.scrubbed)}</span><span>{t`Updates:`}</span><span>{when(p.schedule)}</span>
      {#if changes}<span>{t`Since then:`}</span><span>{t`${changes.added + changes.copied} new, ${changes.updated} changed, ${changes.removed} deleted, ${changes.moved} moved`}</span>{/if}</div>
    <span class="grow"></span>
    <p class="muted">{t`This is not a backup. Files added or changed since the last update aren't protected, and one protection disk covers one failed disk.`}</p>
    <div class="row wrap"><button disabled={running} onclick={() => act('sync', { force: false })}>{t`Update now`}</button><button disabled={running} onclick={() => act('check')} title={t`Reads everything to find damaged files`}>{t`Check all`}</button><button disabled={running || looking} onclick={look}>{looking ? t`Looking...` : t`What's new`}</button><button disabled={running || never(p.success)} onclick={undelete}>{t`Undelete...`}</button>
      <span class="grow"></span><button disabled={running} onclick={edit}>{t`Change...`}</button><button disabled={running} onclick={off}>{t`Turn off...`}</button></div>
  {/if}
</div>

<style>
  .body { gap: 8px; } p { margin: 0; } .list-box { overflow: auto; padding: 2px; min-height: 60px; } .none { padding: 8px; } .form { gap: 4px 10px; }
  .tip { display: flex; align-items: center; gap: 10px; padding: 8px; background: var(--tip); color: var(--tip-text); border: 1px solid var(--tip-line); } .mini { min-width: 0; min-height: 0; padding: 1px 6px; }
</style>
