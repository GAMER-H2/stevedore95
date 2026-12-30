<script lang="ts">
  // File Sharing: folders that other computers can open over SMB.
  import { t, tr } from '../../lib/i18n'
  import Rich, { SLOT } from '../../ui/Rich.svelte'
  import { api, get, post, q } from '../../lib/api'
  import { alert, confirm, showError } from '../../lib/dialogs.svelte'
  import { mount, openShare, quiet, setLogin, system } from '../../lib/mount.svelte'
  import { macPath, winPath } from '../../lib/pc'
  import { openSettings } from '../../lib/programs'
  import { isAdmin, session } from '../../lib/session.svelte'
  import { job } from '../../lib/storage'
  import type { Sharing, ShareView } from '../../lib/types'
  import { open } from '../../lib/windows/wm.svelte'
  import Icon from '../../ui/Icon.svelte'

  let data = $state<Sharing | null>(null)
  let error = $state('')
  let picked = $state('')
  const s = $derived(data?.shares.find((x) => x.name === picked) ?? data?.shares[0])
  const host = location.hostname

  const load = () => get<Sharing>('/shares').then((d) => ((data = d), (error = '')), (e) => (error = e.message))
  load()
  async function act(path: string) {
    if (await job(path, {}, t`File Sharing`)) await load()
  }
  async function plain(path: string) {
    await post(path).catch(showError)
    await load()
  }
  async function takeOver() {
    if (await confirm(t`${tr(data?.taken ?? '')}\n\nTurn that one off and use Stevedore95's file sharing instead? Its settings are kept in /etc/samba, but the folders it shares can no longer be opened from other computers.`, t`File Sharing`, t`Turn It Off`, 'warning')) await act('/shares/replace')
  }
  const edit = (share?: ShareView) => open('share', { share, done: load }, share ? { title: t`${share.name} Properties` } : {})
  async function linuxOff() {
    if (await confirm(t`Turn off Instant Mount for Linux computers?\n\nOpen folders are disconnected. Using Instant Mount on Linux turns it on again.`, t`File Sharing`, t`Turn off`, 'warning')) await plain('/shares/linux-off')
  }
  const login = async () => void ((await setLogin()) && (await load()))
  async function remove() {
    if (!s || !(await confirm(t`Stop sharing ${s.name}?\n\nThe folder and its files stay on the server.`, t`Stop Sharing`, t`Stop Sharing`, 'warning'))) return
    await api('DELETE', '/shares/' + q(s.name)).catch(showError)
    await load()
  }
  const kind = (x: ShareView) => (x.for ? t`Only ${x.users[0]?.name ?? session.user?.name} (Instant Mount)` : isAdmin() ? (x.guest ? x.guest === 'write' ? t`Without password (read and write)` : t`Without password (read)` : x.readOnly ? t`Read only` : t`Read and write`) : x.access === 'write' ? t`Read and write` : t`Read only`)
</script>

<div class="body col">
  {#if error}<p><Icon name="error" /> {error}</p><div><button onclick={load}>{t`Try again`}</button></div>
  {:else if !data}<p>{t`Loading...`}</p>
  {:else}{#if data.sftp}<div class="tip"><span class="grow">{data.sftp.blocked ? t`The firewall on this server blocks Instant Mount for Linux computers (port ${data.sftp.port}).` : t`Instant Mount for Linux computers is on (port ${data.sftp.port}).`}</span>{#if data.sftp.blocked}<button onclick={() => plain('/shares/unblock')}>{t`Allow it`}</button>{/if}<button onclick={linuxOff}>{t`Turn off...`}</button></div>{/if}
  {#if isAdmin() && !data.installed}
    <div class="tip"><span class="grow">{t`File sharing lets Windows, Mac and Linux computers open folders on this server. It works on your network and over a VPN such as Tailscale. It needs Samba, which isn't installed yet.`}</span><button onclick={() => act('/shares/install')}>{t`Install`}</button></div>
  {:else}
    {#if data.taken && !data.running}<div class="tip"><span class="grow">{tr(data.taken)}</span>{#if data.taken.includes('service')}<button onclick={takeOver}>{t`Use this instead...`}</button>{/if}</div>{/if}
    {#if isAdmin() && data.shares.length && !data.running && !data.taken}<div class="tip"><span class="grow">{t`File sharing has stopped.`}</span><button onclick={() => plain('/shares/restart')}>{t`Start`}</button></div>{/if}
    {#if data.blocked}<div class="tip"><span class="grow">{t`The firewall on this server (ufw) blocks file sharing.`}</span><button onclick={() => plain('/shares/unblock')}>{t`Allow it`}</button></div>{/if}
    {#if data.shares.length && !data.nameOK}<div class="tip"><span class="grow">{isAdmin() ? t`Your user name has characters that don't work for file sharing.` : t`Your user name has characters that don't work for file sharing. Ask an admin to change it.`}</span>{#if isAdmin()}<button onclick={() => openSettings('accounts', 'people')}>{t`Change it...`}</button>{/if}</div>
    {:else if data.shares.length && !data.ready}<div class="tip"><span class="grow">{t`Your password isn't set up for file sharing yet.`}</span><button onclick={login}>{t`Set up...`}</button></div>{/if}
    <div class="sunken grow list-box">
      <table class="list"><thead><tr><th>{t`Name`}</th>{#if isAdmin()}<th>{t`Folder`}</th>{/if}<th>{t`Access`}</th></tr></thead><tbody>
        {#each data.shares as x (x.name)}
          <tr class={{ sel: s?.name === x.name }} onclick={() => (picked = x.name)} ondblclick={() => isAdmin() && !x.for && edit(x)}><td><Icon name="share" /> {x.name}</td>{#if isAdmin()}<td>{x.path}</td>{/if}<td>{kind(x)}</td></tr>
        {/each}
      </tbody></table>
      {#if !data.shares.length}<p class="muted none">{isAdmin() ? t`Nothing is shared yet.` : t`No folders are shared with you.`}</p>{/if}
    </div>
    {#if s}
      <fieldset class="how selectable"><legend>{t`How to open ${s.name}`}</legend>
        <div class="form">
          <span>{t`Windows:`}</span><span><Rich text={t`type ${SLOT} in File Explorer's address bar`}><b>{winPath(host, s.name)}</b></Rich></span>
          <span>{t`Mac:`}</span><span><Rich text={t`in Finder, choose Go, then Connect to Server, and enter ${SLOT}`}><b>{macPath(host, s.name)}</b></Rich></span>
          <span>{t`Linux:`}</span><span><Rich text={t`enter ${SLOT} in the file manager`}><b>{macPath(host, s.name)}</b></Rich></span>
          <span>{t`Login:`}</span><span>{s.guest ? t`not needed` : t`${session.user?.name} and your Stevedore95 password`}</span>
          {#if isAdmin() && s.users.length}<span>{t`Users:`}</span><span>{#each s.users as u, i (u.name)}{i ? ', ' : ''}{u.name} ({u.access === 'write' ? t`read and write` : t`read`}{u.ready ? '' : t`, has to log in to Stevedore95 once first`}){/each}</span>{/if}
        </div>
      </fieldset>
    {/if}
    <div class="row wrap">
      {#if isAdmin()}<button onclick={() => edit()} disabled={!!data.taken && !data.running}>{t`Share a folder...`}</button><button disabled={!s || !!s.for} onclick={() => edit(s)}>{t`Properties...`}</button>{/if}
      {#if isAdmin() || s?.for}<button disabled={!s} onclick={remove}>{t`Stop sharing...`}</button>{/if}
      {#if system && s?.access}<button disabled={!data.nameOK} onclick={() => (system === 'linux' && s.path ? mount(s.path) : openShare(s.name, '', data!.ready)).then(load)}>{t`Instant Mount`}</button>{/if}
      {#if isAdmin()}<span class="grow"></span><button onclick={() => alert(t`Admins can open every shared folder. Limited users can open the ones inside folders they were given in Settings, under Accounts, with the same rights as there.`, t`File Sharing`)}>{t`Who has access?`}</button>{/if}
    </div>
    {#if system}<label class="check"><input type="checkbox" bind:checked={() => !quiet.get(), (on) => quiet.set(!on)} />{t`Show help when Instant Mount opens a folder`}</label>{/if}
  {/if}{/if}
</div>

<style>
  .body { gap: 8px; } p { margin: 0; }
  .how { margin: 0; } .how b { overflow-wrap: anywhere; } .form { align-items: start; gap: 4px 10px; }
</style>
