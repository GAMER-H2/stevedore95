<script lang="ts">
  // Adds a computer that backs up to this server, and shows how to set it up.
  import { post, put } from '../lib/api'
  import { showError } from '../lib/dialogs.svelte'
  import { linuxKopia, linuxMount, macPath, winPath } from '../lib/pc'
  import type { Pc } from '../lib/types'
  import { close, type Win } from '../lib/wm.svelte'
  import Icon from '../ui/Icon.svelte'
  import PathInput from '../ui/PathInput.svelte'
  let { win, computer, done }: { win: Win; computer?: Pc; done: () => void } = $props()
  // svelte-ignore state_referenced_locally
  let c = $state<Pc | undefined>(computer)
  // svelte-ignore state_referenced_locally
  let form = $state({ name: computer?.name ?? '', system: computer?.system ?? 'windows', path: '', limitGB: computer?.limitGB ?? 500, warnDays: computer?.warnDays ?? 7 })
  let busy = $state(false)
  let tab = $state('Setup')
  const host = location.hostname

  async function save(e: SubmitEvent) {
    e.preventDefault()
    busy = true
    try {
      if (c) {
        await put('/computers/' + c.id, { ...form })
        done()
        close(win)
      } else {
        c = await post<Pc>('/computers', { ...form, path: form.path.trim() })
        win.title = c.name
        done()
      }
    } catch (err) {
      showError(err, 'Computer Backups')
    }
    busy = false
  }
</script>

{#snippet limits()}
  <label for="l{win.id}">Space limit:</label><span class="row"><input id="l{win.id}" type="number" min="0" max="1000000" bind:value={form.limitGB} style="width: 80px" /> GB (0 for no limit)</span>
  <label for="d{win.id}">Alert after:</label><span class="row"><input id="d{win.id}" type="number" min="0" max="365" bind:value={form.warnDays} style="width: 80px" /> days without a backup (0 for never)</span>
{/snippet}

{#if !c}
  <form class="body col" onsubmit={save}>
    <div class="form">
      <label for="n{win.id}">Name:</label><input id="n{win.id}" type="text" bind:value={form.name} maxlength="40" placeholder="Anna's laptop" required />
      <label for="s{win.id}">System:</label><select id="s{win.id}" bind:value={form.system}><option value="windows">Windows</option><option value="mac">Mac</option><option value="linux">Linux</option></select>
      <label for="p{win.id}">Keep it in:</label><PathInput id="p{win.id}" bind:value={form.path} placeholder="/mnt/disk1/Computer Backups" />
      {@render limits()}
    </div>
    <p class="muted" style="margin-top: 14px">The computer gets a folder of its own in there, with a separate login that opens nothing else. You then set up the backup program on the computer itself, so that it backs up whenever it can reach this server.</p>
    <span class="grow"></span>
    <div class="row end"><button class="default" disabled={busy || !form.path.trim()}>Add</button><button type="button" onclick={() => close(win)}>Cancel</button></div>
  </form>
{:else}
  <div class="col all">
    <div class="tabs">{#each ['Setup', 'Limits'] as t (t)}<button class={{ sel: tab === t }} onclick={() => (tab = t)}>{t}</button>{/each}</div>
    {#if tab === 'Limits'}
      <form class="panel body col" onsubmit={save}><div class="form"><label for="n{win.id}">Name:</label><input id="n{win.id}" type="text" bind:value={form.name} maxlength="40" required /><span>Folder:</span><span class="selectable">{c.path}</span>{@render limits()}</div>
        <span class="grow"></span><div class="row end"><button class="default" disabled={busy}>OK</button></div></form>
    {:else}
      <div class="panel body selectable">
        <div class="form login"><span>Address:</span><b>{c.system === 'windows' ? winPath(host, c.share) : macPath(host, c.share)}</b><span>User name:</span><b>{c.login}</b><span>Password:</span><b>{c.password}</b></div>
        {#if c.system === 'mac'}
          <b>With Time Machine, for the whole Mac</b>
          <ol><li>On the Mac, open Finder. Choose Go, then Connect to Server, and enter <b>{macPath(host, c.share)}</b>. Log in as a registered user with the name and password above, and let it remember them.</li>
            <li>Open System Settings, General, Time Machine, and choose Add Backup Disk.</li>
            <li>Pick <b>{c.share}</b> and turn on encryption if you like.</li></ol>
          <p>The Mac then backs up by itself every hour while it can reach this server, also over a VPN if it was connected to the server's VPN address. To get files back, use Time Machine or the Migration Assistant.</p>
        {:else if c.system === 'windows'}
          <b>For your files: File History, built into Windows</b>
          <ol><li>Open <b>{winPath(host, c.share)}</b> in File Explorer once and log in with the name and password above. Tick "Remember my credentials".</li>
            <li>Open Control Panel, File History, Select drive, Add network location, and choose the same address.</li><li>Choose Turn on. It saves changed files every hour.</li></ol>
          <b>For chosen folders, encrypted: Kopia</b>
          <ol><li>Install <a href="https://kopia.io/docs/installation/" target="_blank" rel="noreferrer">KopiaUI</a>, choose Local Directory or NAS, and enter the address above.</li><li>Add the folders and a schedule. Let KopiaUI start with Windows.</li></ol>
          <b>For the whole computer: Veeam Agent for Windows (free edition)</b>
          <ol><li>Install <a href="https://www.veeam.com/products/free/microsoft-windows.html" target="_blank" rel="noreferrer">Veeam Agent</a> and make a recovery USB stick when it offers to.</li><li>Create a job for the entire computer, choose Shared folder as the destination, and enter the address, name and password above.</li></ol>
        {:else}
          <p><b>1. Connect the space.</b> On the computer (Debian, Ubuntu and similar), run:</p>
          <pre class="sunken">{linuxMount(c, host)}</pre>
          <p><b>2. Back up every day with <a href="https://kopia.io/docs/installation/" target="_blank" rel="noreferrer">Kopia</a>.</b> Install it, then run these. It asks for a new password that encrypts the backup: write it down, because nobody can restore without it.</p>
          <pre class="sunken">{linuxKopia()}</pre>
          <p>To get files back: <b>sudo kopia snapshot list</b>, then <b>sudo kopia restore ID folder</b>.</p>
        {/if}
        <p class="muted"><Icon name="info" /> The address is the one your browser uses now. Away from home, use the server's VPN address instead.</p>
      </div>
    {/if}
    <div class="row end foot"><button onclick={() => close(win)}>Close</button></div>
  </div>
{/if}

<style>
  .all { flex: 1; padding: 6px; } .foot { padding-top: 6px; } .login { margin-bottom: 12px; padding: 8px; background: var(--tip); border: 1px solid #000; gap: 4px 10px; } .login b { overflow-wrap: anywhere; }
  ol { margin: 4px 0 10px; padding-left: 20px; } li { margin-bottom: 3px; } p { margin: 0 0 8px; }
  pre { padding: 6px; margin: 0 0 10px; overflow-x: auto; font: 11px/1.4 'Courier New', monospace; }
</style>
