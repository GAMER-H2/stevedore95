<script lang="ts">
  // File Sharing: folders that other computers can open over SMB.
  import { api, get, post, q } from '../lib/api'
  import { alert, confirm, password, showError } from '../lib/dialogs.svelte'
  import { macPath, winPath } from '../lib/pc'
  import { isAdmin, session } from '../lib/session.svelte'
  import { job } from '../lib/storage'
  import type { Sharing, ShareView } from '../lib/types'
  import { open } from '../lib/wm.svelte'
  import Icon from '../ui/Icon.svelte'

  let data = $state<Sharing | null>(null)
  let error = $state('')
  let picked = $state('')
  const s = $derived(data?.shares.find((x) => x.name === picked) ?? data?.shares[0])
  const host = location.hostname

  const load = () => get<Sharing>('/shares').then((d) => ((data = d), (error = '')), (e) => (error = e.message))
  load()
  async function act(path: string) {
    if (await job(path, {}, 'File Sharing')) await load()
  }
  async function plain(path: string) {
    await post(path).catch(showError)
    await load()
  }
  async function takeOver() {
    if (await confirm(`${data?.taken}\n\nTurn that one off and use Stevedore95's file sharing instead? Its settings are kept in /etc/samba, but the folders it shares can no longer be opened from other computers.`, 'File Sharing', 'Turn It Off', 'warning')) await act('/shares/replace')
  }
  const edit = (share?: ShareView) => open('share', { share, done: load }, share ? { title: `${share.name} Properties` } : {})
  async function login() {
    const pw = await password('Type your Stevedore95 password. Shared folders will then accept your user name with this password.', 'Set Up File Sharing')
    if (!pw) return
    await post('/shares/password', { password: pw }).catch((e) => showError(e, 'File Sharing'))
    await load()
  }
  async function remove() {
    if (!s || !(await confirm(`Stop sharing ${s.name}?\n\nThe folder and its files stay on the server.`, 'Stop Sharing', 'Stop Sharing', 'warning'))) return
    await api('DELETE', '/shares/' + q(s.name)).catch(showError)
    await load()
  }
  const kind = (x: ShareView) => (isAdmin() ? (x.guest ? `Without password (${x.guest === 'write' ? 'read and write' : 'read'})` : x.readOnly ? 'Read only' : 'Read and write') : x.access === 'write' ? 'Read and write' : 'Read only')
</script>

<div class="body col">
  {#if error}<p><Icon name="error" /> {error}</p><div><button onclick={load}>Try again</button></div>
  {:else if !data}<p>Loading...</p>
  {:else if isAdmin() && !data.installed}
    <div class="tip"><span class="grow">File sharing lets Windows, Mac and Linux computers open folders on this server. It works on your network and over a VPN such as Tailscale. It needs Samba, which isn't installed yet.</span><button onclick={() => act('/shares/install')}>Install</button></div>
  {:else}
    {#if data.taken && !data.running}<div class="tip"><span class="grow">{data.taken}</span>{#if data.taken.includes('service')}<button onclick={takeOver}>Use this instead...</button>{/if}</div>{/if}
    {#if isAdmin() && data.shares.length && !data.running && !data.taken}<div class="tip"><span class="grow">File sharing has stopped.</span><button onclick={() => plain('/shares/restart')}>Start</button></div>{/if}
    {#if data.blocked}<div class="tip"><span class="grow">The firewall on this server (ufw) blocks file sharing.</span><button onclick={() => plain('/shares/unblock')}>Allow it</button></div>{/if}
    {#if data.shares.length && !data.nameOK}<div class="tip"><span>Your user name has characters that don't work for file sharing. {isAdmin() ? 'Change it in Settings, under Accounts.' : 'Ask an admin to change it.'}</span></div>
    {:else if data.shares.length && !data.ready}<div class="tip"><span class="grow">Your password isn't set up for file sharing yet.</span><button onclick={login}>Set up...</button></div>{/if}
    <div class="sunken grow list-box">
      <table class="list"><thead><tr><th>Name</th>{#if isAdmin()}<th>Folder</th>{/if}<th>Access</th></tr></thead><tbody>
        {#each data.shares as x (x.name)}
          <tr class={{ sel: s?.name === x.name }} onclick={() => (picked = x.name)} ondblclick={() => isAdmin() && edit(x)}><td><Icon name="share" /> {x.name}</td>{#if isAdmin()}<td>{x.path}</td>{/if}<td>{kind(x)}</td></tr>
        {/each}
      </tbody></table>
      {#if !data.shares.length}<p class="muted none">{isAdmin() ? 'Nothing is shared yet.' : 'No folders are shared with you.'}</p>{/if}
    </div>
    {#if s}
      <fieldset class="how selectable"><legend>How to open {s.name}</legend>
        <div class="form">
          <span>Windows:</span><span>type <b>{winPath(host, s.name)}</b> in File Explorer's address bar</span>
          <span>Mac:</span><span>in Finder, choose Go, then Connect to Server, and enter <b>{macPath(host, s.name)}</b></span>
          <span>Linux:</span><span>enter <b>{macPath(host, s.name)}</b> in the file manager</span>
          <span>Login:</span><span>{s.guest ? 'not needed' : `${session.user?.name} and your Stevedore95 password`}</span>
          {#if isAdmin() && s.users.length}<span>Users:</span><span>{#each s.users as u, i (u.name)}{i ? ', ' : ''}{u.name} ({u.access === 'write' ? 'read and write' : 'read'}{u.ready ? '' : ', has to log in to Stevedore95 once first'}){/each}</span>{/if}
        </div>
      </fieldset>
    {/if}
    {#if isAdmin()}
      <div class="row wrap"><button onclick={() => edit()} disabled={!!data.taken && !data.running}>Share a folder...</button><button disabled={!s} onclick={() => edit(s)}>Properties...</button><button disabled={!s} onclick={remove}>Stop sharing</button>
        <span class="grow"></span><button onclick={() => alert('Admins can open every shared folder. Limited users can open the ones inside folders they were given in Settings, under Accounts, with the same rights as there.', 'File Sharing')}>Who has access?</button></div>
    {/if}
  {/if}
</div>

<style>
  .body { gap: 8px; } p { margin: 0; }
  .tip { display: flex; align-items: center; gap: 10px; padding: 8px; background: var(--tip); border: 1px solid #000; }
  .list-box { overflow: auto; padding: 2px; min-height: 80px; } .none { padding: 8px; }
  .how { margin: 0; } .how b { overflow-wrap: anywhere; } .form { align-items: start; gap: 4px 10px; }
</style>
