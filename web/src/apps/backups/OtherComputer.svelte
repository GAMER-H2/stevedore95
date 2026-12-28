<script lang="ts">
  // Adds a computer that backs up to this server, and shows how to set it up.
  import { t } from '../../lib/i18n'
  import Rich, { SLOT, SLOT2 } from '../../ui/Rich.svelte'
  import { post, put } from '../../lib/api'
  import { showError } from '../../lib/dialogs.svelte'
  import { linuxKopia, linuxMount, macPath, winPath } from '../../lib/pc'
  import type { Pc } from '../../lib/types'
  import { close, type Win } from '../../lib/windows/wm.svelte'
  import Icon from '../../ui/Icon.svelte'
  import PathInput from '../../ui/PathInput.svelte'
  let { win, computer, done }: { win: Win; computer?: Pc; done: () => void } = $props()
  // svelte-ignore state_referenced_locally
  let c = $state<Pc | undefined>(computer)
  // svelte-ignore state_referenced_locally
  let form = $state({ name: computer?.name ?? '', system: computer?.system ?? 'windows', path: '', limitGB: computer?.limitGB ?? 500, warnDays: computer?.warnDays ?? 7 })
  let busy = $state(false)
  let tab = $state(t`Setup`)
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
      showError(err, t`Computer Backups`)
    }
    busy = false
  }
</script>

{#snippet limits()}
  <label for="l{win.id}">{t`Space limit:`}</label><span class="row"><input id="l{win.id}" type="number" min="0" max="1000000" bind:value={form.limitGB} style="width: 80px" /> {t`GB (0 for no limit)`}</span>
  <label for="d{win.id}">{t`Alert after:`}</label><span class="row"><input id="d{win.id}" type="number" min="0" max="365" bind:value={form.warnDays} style="width: 80px" /> {t`days without a backup (0 for never)`}</span>
{/snippet}

{#if !c}
  <form class="body col" onsubmit={save}>
    <div class="form">
      <label for="n{win.id}">{t`Name:`}</label><input id="n{win.id}" type="text" bind:value={form.name} maxlength="40" placeholder={t`Anna's laptop`} required />
      <label for="s{win.id}">{t`System:`}</label><select id="s{win.id}" bind:value={form.system}><option value="windows">{t`Windows`}</option><option value="mac">{t`Mac`}</option><option value="linux">{t`Linux`}</option></select>
      <label for="p{win.id}">{t`Keep it in:`}</label><PathInput id="p{win.id}" bind:value={form.path} placeholder="/mnt/disk1/Computer Backups" />
      {@render limits()}
    </div>
    <p class="muted" style="margin-top: 14px">{t`The computer gets a folder of its own in there, with a separate login that opens nothing else. You then set up the backup program on the computer itself, so that it backs up whenever it can reach this server.`}</p>
    <span class="grow"></span>
    <div class="row end"><button class="default" disabled={busy || !form.path.trim()}>{t`Add`}</button><button type="button" onclick={() => close(win)}>{t`Cancel`}</button></div>
  </form>
{:else}
  <div class="col all">
    <div class="tabs">{#each [t`Setup`, t`Limits`] as x (x)}<button class={{ sel: tab === x }} onclick={() => (tab = x)}>{x}</button>{/each}</div>
    {#if tab === t`Limits`}
      <form class="panel body col" onsubmit={save}><div class="form"><label for="n{win.id}">{t`Name:`}</label><input id="n{win.id}" type="text" bind:value={form.name} maxlength="40" required /><span>{t`Folder:`}</span><span class="selectable">{c.path}</span>{@render limits()}</div>
        <span class="grow"></span><div class="row end"><button class="default" disabled={busy}>{t`OK`}</button></div></form>
    {:else}
      <div class="panel body selectable">
        <div class="form login"><span>{t`Address:`}</span><b>{c.system === 'windows' ? winPath(host, c.share) : macPath(host, c.share)}</b><span>{t`User name:`}</span><b>{c.login}</b><span>{t`Password:`}</span><b>{c.password}</b></div>
        {#if c.system === 'mac'}
          <b>{t`With Time Machine, for the whole Mac`}</b>
          <ol><li><Rich text={t`On the Mac, open Finder. Choose Go, then Connect to Server, and enter ${SLOT}. Log in as a registered user with the name and password above, and let it remember them.`}><b>{macPath(host, c.share)}</b></Rich></li>
            <li>{t`Open System Settings, General, Time Machine, and choose Add Backup Disk.`}</li>
            <li><Rich text={t`Pick ${SLOT} and turn on encryption if you like.`}><b>{c.share}</b></Rich></li></ol>
          <p>{t`The Mac then backs up by itself every hour while it can reach this server, also over a VPN if it was connected to the server's VPN address. To get files back, use Time Machine or the Migration Assistant.`}</p>
        {:else if c.system === 'windows'}
          <b>{t`For your files: File History, built into Windows`}</b>
          <ol><li><Rich text={t`Open ${SLOT} in File Explorer once and log in with the name and password above. Tick "Remember my credentials".`}><b>{winPath(host, c.share)}</b></Rich></li>
            <li>{t`Open Control Panel, File History, Select drive, Add network location, and choose the same address.`}</li><li>{t`Choose Turn on. It saves changed files every hour.`}</li></ol>
          <b>{t`For chosen folders, encrypted: Kopia`}</b>
          <ol><li><Rich text={t`Install ${SLOT}, choose Local Directory or NAS, and enter the address above.`}><a href="https://kopia.io/docs/installation/" target="_blank" rel="noreferrer">KopiaUI</a></Rich></li><li>{t`Add the folders and a schedule. Let KopiaUI start with Windows.`}</li></ol>
          <b>{t`For the whole computer: Veeam Agent for Windows (free edition)`}</b>
          <ol><li><Rich text={t`Install ${SLOT} and make a recovery USB stick when it offers to.`}><a href="https://www.veeam.com/products/free/microsoft-windows.html" target="_blank" rel="noreferrer">Veeam Agent</a></Rich></li><li>{t`Create a job for the entire computer, choose Shared folder as the destination, and enter the address, name and password above.`}</li></ol>
        {:else}
          <p><b>{t`1. Connect the space.`}</b> {t`On the computer, install the package cifs-utils, then run:`}</p>
          <pre class="sunken">{linuxMount(c, host)}</pre>
          <p><b><Rich text={t`2. Back up every day with ${SLOT}.`}><a href="https://kopia.io/docs/installation/" target="_blank" rel="noreferrer">Kopia</a></Rich></b> {t`Install it, then run these. It asks for a new password that encrypts the backup: write it down, because nobody can restore without it.`}</p>
          <pre class="sunken">{linuxKopia()}</pre>
          <p><Rich text={t`To get files back: ${SLOT}, then ${SLOT2}.`}><b>sudo kopia snapshot list</b>{#snippet second()}<b>sudo kopia restore ID folder</b>{/snippet}</Rich></p>
        {/if}
        <p class="muted"><Icon name="info" /> {t`The address is the one your browser uses now. Away from home, use the server's VPN address instead.`}</p>
      </div>
    {/if}
    <div class="row end foot"><button onclick={() => close(win)}>{t`Close`}</button></div>
  </div>
{/if}

<style>
  .foot { padding-top: 6px; } .login { margin-bottom: 12px; padding: 8px; background: var(--tip); color: var(--tip-text); border: 1px solid var(--tip-line); gap: 4px 10px; } .login b { overflow-wrap: anywhere; }
  ol { margin: 4px 0 10px; padding-left: 20px; } li { margin-bottom: 3px; } p { margin: 0 0 8px; }
  pre { padding: 6px; margin: 0 0 10px; overflow-x: auto; }
</style>
