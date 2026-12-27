<script lang="ts">
  // Adds a user or changes one.
  import { post, put, q } from '../lib/api'
  import { showError } from '../lib/dialogs.svelte'
  import { session } from '../lib/session.svelte'
  import type { Folder, User } from '../lib/types'
  import { close, type Win } from '../lib/wm.svelte'
  let { win, user, done }: { win: Win; user?: User; done: () => void } = $props()
  // svelte-ignore state_referenced_locally
  let form = $state({ name: user?.name ?? '', password: '', role: user?.role ?? 'user', runApps: user?.runApps ?? false })
  // svelte-ignore state_referenced_locally
  let folders = $state<Folder[]>(user?.folders.map((f) => ({ ...f })) ?? [])
  let busy = $state(false)
  const self = $derived(user?.id === session.user?.id)

  async function save(e: SubmitEvent) {
    e.preventDefault()
    busy = true
    try {
      const body = { ...form, folders: folders.filter((f) => f.path.trim()).map((f) => ({ ...f, path: f.path.trim() })) }
      if (user) await put('/users/' + q(user.id), body)
      else await post('/users', body)
      if (self) session.user = { ...session.user!, name: form.name.trim() }
      done()
      close(win)
    } catch (err) {
      showError(err, 'User')
    }
    busy = false
  }
</script>

<form class="body col" onsubmit={save}>
  <div class="form">
    <label for="n{win.id}">User name:</label><input id="n{win.id}" type="text" bind:value={form.name} maxlength="32" autocomplete="off" required />
    {#if !self}
      <label for="p{win.id}">{user ? 'New password:' : 'Password:'}</label>
      <input id="p{win.id}" type="password" bind:value={form.password} autocomplete="new-password" required={!user} placeholder={user ? 'leave empty to keep it' : ''} />
    {/if}
    {#if form.role === 'owner'}<span>Type:</span><span>Owner</span>
    {:else}
      <label for="r{win.id}">Type:</label>
      <select id="r{win.id}" bind:value={form.role} disabled={session.user?.role !== 'owner'}><option value="user">Limited user</option><option value="admin">Admin</option></select>
      {#if session.user?.role !== 'owner'}<span class="help">Only the owner can change this.</span>{/if}
    {/if}
  </div>
  {#if form.role === 'user'}
    <fieldset class="grow col" style="margin-top: 12px"><legend>Files this user can open</legend>
      <div class="folders">
        {#each folders as f, i (f)}
          <div class="row"><input class="grow" type="text" bind:value={f.path} placeholder="/mnt/..." aria-label="Folder" spellcheck="false" />
            <select bind:value={f.write} aria-label="Access"><option value={false}>Read only</option><option value={true}>Read and write</option></select>
            <button type="button" class="mini" onclick={() => folders.splice(i, 1)}>Remove</button></div>
        {:else}<p class="muted">None. This user can't open any files.</p>{/each}
      </div>
      <div><button type="button" onclick={() => folders.push({ path: '', write: false })}>Add folder</button></div>
    </fieldset>
    <label class="check"><input type="checkbox" bind:checked={form.runApps} />Can start, stop and restart apps</label>
  {:else}<p class="muted" style="margin-top: 12px">Has full control of the server, including its files and a terminal.</p><span class="grow"></span>{/if}
  <div class="row end" style="margin-top: 12px"><button class="default" disabled={busy}>OK</button><button type="button" onclick={() => close(win)}>Cancel</button></div>
</form>

<style>
  .folders { flex: 1; min-height: 60px; overflow: auto; display: flex; flex-direction: column; gap: 5px; margin-bottom: 8px; }
  .folders select { width: 112px; } .mini { min-width: 0; padding: 3px 8px; }
</style>
