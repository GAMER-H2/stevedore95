<script lang="ts">
  // The Accounts tab in Settings.
  import { t } from '../../lib/i18n'
  import { api, get, post, q } from '../../lib/api'
  import { confirm, password, showError } from '../../lib/dialogs.svelte'
  import { isAdmin, session } from '../../lib/session.svelte'
  import { roleNames, type Settings, type User } from '../../lib/types'
  import { open } from '../../lib/windows/wm.svelte'
  import Face from '../../ui/Face.svelte'
  import Password from './Password.svelte'
  import Pictured from './UserPicture.svelte'
  import Sessions from './Sessions.svelte'

  let { form = $bindable(), id }: { form: Settings; id: number } = $props()
  let users = $state<User[]>([])
  let picked = $state('')
  const u = $derived(users.find((x) => x.id === picked))
  const me = $derived(session.user!)
  const owner = $derived(me.role === 'owner')
  /** Admins look after limited users; only the owner looks after admins. */
  const mine = $derived(!!u && (owner || u.role === 'user' || u.id === me.id))

  const load = () => get<User[]>('/users').then((l) => (users = l), showError)
  if (isAdmin()) load()
  const edit = (user?: User) => open('account', { user, done: load }, { title: user ? t`${user.name} Properties` : t`New User` })

  async function remove() {
    if (!u || !(await confirm(t`Delete the user ${u.name}?\n\nThey are logged off everywhere. Files on the server are not touched.`, t`Delete User`, t`Delete`, 'warning'))) return
    await api('DELETE', '/users/' + q(u.id)).catch(showError)
    load()
  }
  async function transfer() {
    if (!u) return
    const pw = await password(t`Make ${u.name} the owner?\n\nThey will be able to add and remove admins, including you. You stay an admin, and only they can give the role back.\n\nType your own password to confirm:`, t`Hand Over Ownership`)
    if (!pw) return
    try {
      await post(`/users/${q(u.id)}/transfer`, { password: pw })
      session.user = { ...me, role: 'admin' }
    } catch (e) {
      showError(e, t`Hand Over Ownership`)
    }
    load()
  }
</script>

<fieldset data-section="picture"><legend>{t`Your picture`}</legend><Pictured user={me} done={isAdmin() ? load : undefined} />{#if !isAdmin()}<p class="muted">{t`Some themes show it in the Start menu.`}</p>{/if}</fieldset>
<div data-section="password"><Password {id} /></div>
{#if isAdmin()}
<fieldset data-section="people"><legend>{t`People who can use this server`}</legend>
<div class="sunken list-box">
  <table class="list"><thead><tr><th>{t`Name`}</th><th>{t`Type`}</th><th>{t`Access`}</th></tr></thead><tbody>
    {#each users as x (x.id)}
      <tr class={{ sel: picked === x.id }} onclick={() => (picked = x.id)} ondblclick={() => mine && edit(x)}>
        <td><Face user={x} /> {x.name}{x.id === me.id ? t` (you)` : ''}</td><td>{roleNames[x.role]}</td>
        <td>{x.role !== 'user' ? t`Everything` : [x.folders.length === 1 ? t`1 folder` : t`${x.folders.length} folders`, x.runApps && t`start and stop apps`, x.agents && t`agents`].filter(Boolean).join(', ')}</td></tr>
    {/each}
  </tbody></table>
</div>
<div class="row wrap" style="margin-top: 8px">
  <button onclick={() => edit()}>{t`Add...`}</button>
  <button disabled={!mine} onclick={() => edit(u)}>{t`Properties...`}</button>
  <button disabled={!mine || u?.role === 'owner' || u?.id === me.id} onclick={remove}>{t`Delete...`}</button>
  {#if owner}<button disabled={u?.role !== 'admin'} title={t`Select an admin first`} onclick={transfer}>{t`Make owner...`}</button>{/if}
</div>
<p class="muted" style="margin: 10px 0 0">{owner ? t`You are the owner. Only you can make other people admins. Admins control the whole server.` : t`Only the owner can make people admins. Admins control the whole server.`}</p>
</fieldset>
{/if}
<div data-section="sessions"><Sessions bind:form {id} /></div>

<style>
  .list-box { max-height: 240px; } fieldset p { margin: 6px 0 0; }
</style>
