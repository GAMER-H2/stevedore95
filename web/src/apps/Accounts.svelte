<script lang="ts">
  // The Accounts tab in Settings.
  import { api, get, post, q } from '../lib/api'
  import { confirm, password, showError } from '../lib/dialogs.svelte'
  import { session } from '../lib/session.svelte'
  import { roleNames, type User } from '../lib/types'
  import { open } from '../lib/wm.svelte'
  import Icon from '../ui/Icon.svelte'

  let users = $state<User[]>([])
  let picked = $state('')
  const u = $derived(users.find((x) => x.id === picked))
  const me = $derived(session.user!)
  const owner = $derived(me.role === 'owner')
  /** Admins look after limited users; only the owner looks after admins. */
  const mine = $derived(!!u && (owner || u.role === 'user' || u.id === me.id))

  const load = () => get<User[]>('/users').then((l) => (users = l), showError)
  load()
  const edit = (user?: User) => open('account', { user, done: load }, { title: user ? `${user.name} Properties` : 'New User' })

  async function remove() {
    if (!u || !(await confirm(`Delete the user ${u.name}?\n\nThey are logged off everywhere. Files on the server are not touched.`, 'Delete User', 'Delete', 'warning'))) return
    await api('DELETE', '/users/' + q(u.id)).catch(showError)
    load()
  }
  async function transfer() {
    if (!u) return
    const pw = await password(`Make ${u.name} the owner?\n\nThey will be able to add and remove admins, including you. You stay an admin, and only they can give the role back.\n\nType your own password to confirm:`, 'Hand Over Ownership')
    if (!pw) return
    try {
      await post(`/users/${q(u.id)}/transfer`, { password: pw })
      session.user = { ...me, role: 'admin' }
    } catch (e) {
      showError(e, 'Hand Over Ownership')
    }
    load()
  }
</script>

<div class="sunken grow list-box">
  <table class="list"><thead><tr><th>Name</th><th>Type</th><th>Access</th></tr></thead><tbody>
    {#each users as x (x.id)}
      <tr class={{ sel: picked === x.id }} onclick={() => (picked = x.id)} ondblclick={() => mine && edit(x)}>
        <td><Icon name="user" /> {x.name || '(no name yet)'}{x.id === me.id ? ' (you)' : ''}</td><td>{roleNames[x.role]}</td>
        <td>{x.role !== 'user' ? 'Everything' : [`${x.folders.length} folder(s)`, x.runApps && 'start and stop apps'].filter(Boolean).join(', ')}</td></tr>
    {/each}
  </tbody></table>
</div>
<div class="row wrap" style="margin-top: 8px">
  <button onclick={() => edit()}>Add...</button>
  <button disabled={!mine} onclick={() => edit(u)}>Properties...</button>
  <button disabled={!mine || u?.role === 'owner' || u?.id === me.id} onclick={remove}>Delete</button>
  {#if owner}<button disabled={u?.role !== 'admin'} title="Select an admin first" onclick={transfer}>Make owner...</button>{/if}
</div>
<p class="muted" style="margin: 10px 0 0">{owner ? 'You are the owner. Only you can make other people admins.' : 'Only the owner can make people admins.'} Admins control the whole server.</p>

<style>
  .list-box { min-height: 100px; overflow: auto; padding: 2px; flex: 1; }
</style>
