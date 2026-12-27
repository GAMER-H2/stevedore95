<script lang="ts">
  // Sets up a scheduled backup or changes one.
  import { post, put } from '../lib/api'
  import { alert, confirm, showError } from '../lib/dialogs.svelte'
  import { browse, job } from '../lib/storage'
  import type { Backup } from '../lib/types'
  import { close, type Win } from '../lib/wm.svelte'
  import PathInput from '../ui/PathInput.svelte'
  import ScheduleInput from '../ui/ScheduleInput.svelte'
  let { win, backup, source, name = '', done }: { win: Win; backup?: Backup; source?: string; name?: string; done: () => void } = $props()
  // svelte-ignore state_referenced_locally
  const old = backup && ($state.snapshot(backup) as Backup)
  // svelte-ignore state_referenced_locally
  let form = $state({
    name: old?.name ?? name, sources: old?.sources ?? (source ? [source] : []), exclude: old?.exclude.join('\n') ?? '', dest: old?.dest ?? '', versions: old?.versions ?? true,
    keep: old?.keep ?? 0, schedule: old?.schedule ?? { every: 'day' as const, hour: 3, minute: 0, weekday: 0, day: 1 }, eject: old?.eject ?? false,
  })
  let where = $state(old?.remote ? 'ssh' : 'disk')
  let remote = $state(old?.remote ?? { host: '', port: 22, user: '' })
  let password = $state('')
  let connected = $state(!!old?.remote)
  let busy = $state(false)
  let tab = $state('What')

  async function connect() {
    busy = true
    try {
      await post('/backups/connect', { ...remote, password })
      connected = true
      password = ''
      await alert('Connected. The password was only used once: from now on this server logs in with its own key.', 'Backup')
    } catch (e) {
      showError(e, 'Backup')
    }
    busy = false
  }
  async function save(e: SubmitEvent) {
    e.preventDefault()
    if (!form.sources.length) return void ((tab = 'What'), alert('Add at least one folder to back up.', 'Backup', 'warning'))
    if (!form.dest.trim()) return void ((tab = 'Where'), alert('Choose where the backup is kept.', 'Backup', 'warning'))
    if (where === 'ssh' && !connected) return void ((tab = 'Where'), alert('Connect to the other computer first.', 'Backup', 'warning'))
    busy = true
    try {
      const b = await put<Backup>('/backups', { ...form, exclude: form.exclude.split('\n').map((x) => x.trim()).filter(Boolean), dest: form.dest.trim(), id: old?.id ?? '', paused: old?.paused ?? false, remote: where === 'ssh' ? remote : undefined })
      done()
      close(win)
      if (!old && (await confirm(`${b.name} is set up.${b.sameDisk ? "\n\nIt is on the same disk as the originals, so it won't help if that disk fails." : ''}\n\nMake the first backup now?`, 'Backup', 'Yes'))) await job(`/backups/${b.id}/run`, {}, 'Backup')
      done()
    } catch (err) {
      showError(err, 'Backup')
    }
    busy = false
  }
  const add = () => browse((p) => !form.sources.includes(p) && form.sources.push(p))
</script>

<form class="col all" onsubmit={save}>
  <div class="tabs">{#each ['What', 'Where', 'When'] as t (t)}<button type="button" class={{ sel: tab === t }} onclick={() => (tab = t)}>{t}</button>{/each}</div>
  <div class="panel body col">
    {#if tab === 'What'}
      <div class="form"><label for="n{win.id}">Name:</label><input id="n{win.id}" type="text" bind:value={form.name} maxlength="60" placeholder="Photos" /></div>
      <span>Folders to back up:</span>
      <div class="sunken grow folders">{#each form.sources as s, i (s)}<div class="row"><span class="grow">{s}</span><button type="button" class="mini" onclick={() => form.sources.splice(i, 1)}>Remove</button></div>{:else}<p class="muted">None yet.</p>{/each}</div>
      <div class="row"><button type="button" onclick={add}>Add folder...</button><button type="button" disabled={form.sources.includes('/')} onclick={() => (form.sources = ['/'])}>Whole system</button></div>
      <label for="x{win.id}">Leave out (one per line, for example *.tmp or cache/):</label>
      <textarea id="x{win.id}" rows="4" bind:value={form.exclude} spellcheck="false"></textarea>
      {#if form.sources.includes('/')}<p class="muted">The whole system means the system disk. Other disks have to be added as folders of their own backup.</p>{/if}
    {:else if tab === 'Where'}
      <fieldset><legend>Keep the backup on</legend>
        <label class="check"><input type="radio" value="disk" bind:group={where} />A disk or USB drive connected to this server</label>
        <label class="check"><input type="radio" value="ssh" bind:group={where} />Another computer or NAS, over SSH</label>
      </fieldset>
      {#if where === 'ssh'}
        <fieldset><legend>Other computer</legend>
          <div class="form">
            <label for="h{win.id}">Address:</label><span class="row"><input id="h{win.id}" class="grow" type="text" bind:value={remote.host} oninput={() => (connected = false)} placeholder="192.168.0.20" />port <input type="number" min="1" max="65535" bind:value={remote.port} oninput={() => (connected = false)} aria-label="Port" style="width: 60px" /></span>
            <label for="u{win.id}">User name:</label><input id="u{win.id}" type="text" bind:value={remote.user} oninput={() => (connected = false)} autocomplete="off" />
            <label for="w{win.id}">Password:</label><span class="row"><input id="w{win.id}" class="grow" type="password" bind:value={password} autocomplete="new-password" placeholder={connected ? 'connected' : ''} /><button type="button" disabled={busy || !password} onclick={connect}>Connect</button></span>
          </div></fieldset>
        <div class="form"><label for="d{win.id}">Folder there:</label><input id="d{win.id}" type="text" bind:value={form.dest} placeholder="/home/me/backups/server" spellcheck="false" /></div>
      {:else}
        <div class="form"><label for="d{win.id}">Folder:</label><PathInput id="d{win.id}" bind:value={form.dest} placeholder="/mnt/usb/Backup" /></div>
        <p class="muted">Use an empty or new folder. A new USB drive has to be mounted in My Computer first.</p>
        <label class="check"><input type="checkbox" bind:checked={form.eject} />Disconnect the disk after each backup, so that it can be unplugged</label>
      {/if}
      <fieldset><legend>Keep</legend>
        <label class="check"><input type="radio" value={true} bind:group={form.versions} />Dated versions, so that you can go back in time</label>
        {#if form.versions}<div class="sub"><select bind:value={form.keep} aria-label="How many versions"><option value={0}>Fewer the older they get, up to a year</option>{#each [...new Set([3, 7, 14, 30, 90, form.keep])].filter(Boolean).sort((a, b) => a - b) as k (k)}<option value={k}>The last {k}</option>{/each}</select><p class="muted">Files that didn't change take no extra space. The oldest versions are deleted if the disk is full.</p></div>{/if}
        <label class="check"><input type="radio" value={false} bind:group={form.versions} />One plain copy</label>
        {#if !form.versions}<p class="sub muted">Files you delete are also deleted from the copy at the next backup.</p>{/if}
      </fieldset>
    {:else}
      <fieldset><legend>Run this backup</legend><ScheduleInput bind:value={form.schedule} /></fieldset>
      <p class="muted">Times are in the server's time zone. If the server is off or the backup disk isn't connected at that moment, the backup runs as soon as it can.</p>
      <p class="muted">Apps that write all the time, such as databases, are copied as they are at that moment. For those, prefer a time when the app is stopped or use its own export.</p>
    {/if}
  </div>
  <div class="row end foot"><button class="default" disabled={busy}>OK</button><button type="button" onclick={() => close(win)}>Cancel</button></div>
</form>

<style>
  .all { flex: 1; padding: 6px; } .panel { gap: 8px; } p { margin: 0; } .foot { padding-top: 8px; } fieldset { margin: 0; }
  .folders { overflow: auto; padding: 4px; min-height: 60px; overflow-wrap: anywhere; } .mini { min-width: 0; min-height: 0; padding: 2px 6px; }
  label.check { margin: 3px 0; } .sub { margin: 4px 0 6px 19px; display: grid; gap: 4px; justify-items: start; }
</style>
