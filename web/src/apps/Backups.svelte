<script lang="ts">
  // Backups of this server, and of other computers to this server.
  import { api, get, post, q } from '../lib/api'
  import { confirm, showError } from '../lib/dialogs.svelte'
  import { bytes, date } from '../lib/format'
  import { job, never, outcome, when } from '../lib/storage'
  import { poll } from '../lib/state.svelte'
  import type { Backup, Pc } from '../lib/types'
  import { open, type Win } from '../lib/wm.svelte'
  import Icon from '../ui/Icon.svelte'
  let { tab = 'This server' }: { win: Win; tab?: string } = $props()
  // svelte-ignore state_referenced_locally
  let page = $state(tab)
  let jobs = $state<{ backups: Backup[]; installed: boolean } | null>(null)
  let pcs = $state<{ computers: Pc[]; installed: boolean; taken: string; blocked: boolean } | null>(null)
  let pickedJob = $state(''), pickedPc = $state('')
  const b = $derived(jobs?.backups.find((x) => x.id === pickedJob) ?? jobs?.backups[0])
  const c = $derived(pcs?.computers.find((x) => x.id === pickedPc) ?? pcs?.computers[0])

  const load = async () => {
    ;[jobs, pcs] = await Promise.all([get<NonNullable<typeof jobs>>('/backups'), get<NonNullable<typeof pcs>>('/computers')])
  }
  $effect(() => poll(load, 5000))
  const act = async (path: string, body: object = {}) => (await job(path, body, 'Backups'), await load().catch(showError))
  const edit = (backup?: Backup) => open('backup', { backup, done: load }, backup ? { title: `${backup.name} Properties` } : {})
  async function run() {
    if (!b) return
    const done = act(`/backups/${b.id}/run`)
    setTimeout(() => load().catch(() => {}), 800)
    await done
  }
  const pause = async () => b && (await post(`/backups/${b.id}/pause`, { on: !b.paused }).catch(showError), await load().catch(showError))
  async function remove() {
    if (!b || !(await confirm(`Remove the backup ${b.name}?\n\nIt no longer runs. The files that were already backed up stay in ${b.dest}.`, 'Remove Backup', 'Remove', 'warning'))) return
    await api('DELETE', '/backups/' + q(b.id)).catch(showError)
    await load().catch(showError)
  }
  async function removePc() {
    if (!c || !(await confirm(`Remove ${c.name}?\n\nIt can no longer back up to this server. Its backups stay in ${c.path}.`, 'Remove Computer', 'Remove', 'warning'))) return
    await api('DELETE', '/computers/' + q(c.id)).catch(showError)
    await load().catch(showError)
  }
  const copies = (p: Pc) => open('backup', { source: p.path, name: `${p.name} copies`, done: load })
  const systems = { mac: 'Mac', windows: 'Windows', linux: 'Linux' }
</script>

<div class="col all">
  <div class="tabs">{#each ['This server', 'Computers'] as t (t)}<button class={{ sel: page === t }} onclick={() => (page = t)}>{t}</button>{/each}</div>
  <div class="panel body col">
    {#if page === 'This server'}
      {#if !jobs}<p>Loading...</p>
      {:else if !jobs.installed}<div class="tip"><span class="grow">Backups need rsync, which isn't installed yet.</span><button onclick={() => act('/tools/rsync')}>Install</button></div>
      {:else}
        <div class="sunken grow list-box">
          <table class="list"><thead><tr><th>Name</th><th>Last run</th><th>When</th><th>Kept in</th></tr></thead><tbody>
            {#each jobs.backups as x (x.id)}
              <tr class={{ sel: b?.id === x.id }} onclick={() => (pickedJob = x.id)} ondblclick={() => edit(x)}>
                <td><Icon name="backup" /> {x.name}</td><td>{outcome(x.last)}</td><td>{x.paused ? 'Paused' : when(x.schedule)}</td><td>{x.remote ? `${x.remote.host}: ` : ''}{x.dest}</td></tr>
            {/each}
          </tbody></table>
          {#if !jobs.backups.length}<p class="none muted">No backups yet. A backup copies folders of this server to another disk, a USB drive or another computer, on a schedule.</p>{/if}
        </div>
        {#if b}<div class="info selectable">
          {#if b.last.message}<p><Icon name={b.last.status === 'failed' ? 'error' : 'warning'} /> {b.last.message}</p>{/if}
          {#if b.sameDisk}<p><Icon name="warning" /> This backup is on the same disk as the originals, so it won't help if that disk fails.</p>{/if}
          <p>Copies {b.sources.join(', ')}. {b.versions ? 'Keeps dated versions.' : 'Keeps one copy.'} Last worked: {never(b.success) ? 'never' : date(b.success)}.</p>
        </div>{/if}
        <div class="row wrap"><button onclick={() => edit()}>New backup...</button><button disabled={!b || b.last.status === 'running'} onclick={run}>Run now</button><button disabled={!b || never(b.success)} onclick={() => open('restore', { backup: b }, { title: `Restore from ${b!.name}` })}>Restore...</button>
          <span class="grow"></span><button disabled={!b} onclick={pause}>{b?.paused ? 'Resume' : 'Pause'}</button><button disabled={!b || b.last.status === 'running'} onclick={() => edit(b)}>Properties...</button><button disabled={!b} onclick={remove}>Remove</button></div>
      {/if}
    {:else if !pcs}<p>Loading...</p>
    {:else if !pcs.installed}<div class="tip"><span class="grow">Other computers send their backups over file sharing, which isn't installed yet.</span><button onclick={() => act('/shares/install')}>Install</button></div>
    {:else}
      {#if pcs.blocked}<div class="tip"><span>The firewall on this server blocks file sharing. Open File Sharing to allow it.</span></div>{/if}
      {#if pcs.taken && !pcs.computers.length}<div class="tip"><span>{pcs.taken} Open File Sharing to change that.</span></div>{/if}
      <div class="sunken grow list-box">
        <table class="list"><thead><tr><th>Computer</th><th>System</th><th>Last backup</th><th>Space used</th></tr></thead><tbody>
          {#each pcs.computers as x (x.id)}
            <tr class={{ sel: c?.id === x.id }} onclick={() => (pickedPc = x.id)} ondblclick={() => open('pc', { computer: x, done: load }, { title: x.name })}>
              <td><Icon name="computer" /> {x.name}</td><td>{systems[x.system]}</td><td>{x.missing ? 'Its disk is missing' : x.connected ? 'Connected now' : never(x.last) ? 'Not yet' : date(x.last)}</td><td>{bytes(x.used)}{x.limitGB ? ` of ${x.limitGB} GB` : ''}</td></tr>
          {/each}
        </tbody></table>
        {#if !pcs.computers.length}<p class="none muted">Add your Mac, Windows or Linux computers here. Each one gets a private space on this server, and backs up to it by itself whenever it is connected to your network or VPN.</p>{/if}
      </div>
      <p class="muted">The last backup is when a computer last wrote to its space. It is updated after the computer disconnects.</p>
      <div class="row wrap"><button disabled={!!pcs.taken && !pcs.computers.length} onclick={() => open('pc', { done: load })}>Add a computer...</button><button disabled={!c} onclick={() => open('pc', { computer: c, done: load }, { title: c!.name })}>Instructions...</button>
        <span class="grow"></span><button disabled={!c || !jobs?.installed} title="Dated copies of this computer's backups that it can't change or delete" onclick={() => copies(c!)}>Protected copies...</button><button disabled={!c} onclick={removePc}>Remove</button></div>
    {/if}
  </div>
</div>

<style>
  .all { flex: 1; padding: 6px; } .panel { gap: 8px; } p { margin: 0; } .info p { margin-bottom: 4px; }
  .list-box { overflow: auto; padding: 2px; min-height: 80px; } .none { padding: 8px; }
  .tip { display: flex; align-items: center; gap: 10px; padding: 8px; background: var(--tip); border: 1px solid #000; }
</style>
