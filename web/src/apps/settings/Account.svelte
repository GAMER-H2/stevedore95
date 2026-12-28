<script lang="ts">
  // Adds a user or changes one.
  import { t } from '../../lib/i18n'
  import { post, put, q } from '../../lib/api'
  import { showError } from '../../lib/dialogs.svelte'
  import { session } from '../../lib/session.svelte'
  import type { Folder, User } from '../../lib/types'
  import { close, type Win } from '../../lib/windows/wm.svelte'
  import Pictured from './UserPicture.svelte'
  let { win, user, done }: { win: Win; user?: User; done: () => void } = $props()
  // svelte-ignore state_referenced_locally
  let form = $state({ name: user?.name ?? '', password: '', role: user?.role ?? 'user', runApps: user?.runApps ?? false, agents: user?.agents ?? false })
  // svelte-ignore state_referenced_locally
  let folders = $state<Folder[]>(user?.folders.map((f) => ({ ...f })) ?? [])
  // svelte-ignore state_referenced_locally
  let pictured = $state(user)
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
      showError(err, t`User`)
    }
    busy = false
  }
</script>

<form class="body col" onsubmit={save}>
  {#if pictured && !self}<fieldset style="margin: 0 0 12px"><legend>{t`Picture`}</legend><Pictured user={pictured} done={(u) => ((pictured = u), done())} /></fieldset>{/if}
  <div class="form">
    <label for="n{win.id}">{t`User name:`}</label><input id="n{win.id}" type="text" bind:value={form.name} maxlength="32" autocomplete="off" required />
    {#if !self}
      <label for="p{win.id}">{user ? t`New password:` : t`Password:`}</label>
      <input id="p{win.id}" type="password" bind:value={form.password} autocomplete="new-password" required={!user} placeholder={user ? t`leave empty to keep it` : ''} />
    {/if}
    {#if form.role === 'owner'}<span>{t`Type:`}</span><span>{t`Owner`}</span>
    {:else}
      <label for="r{win.id}">{t`Type:`}</label>
      <select id="r{win.id}" bind:value={form.role} disabled={session.user?.role !== 'owner'}><option value="user">{t`Limited user`}</option><option value="admin">{t`Admin`}</option></select>
      {#if session.user?.role !== 'owner'}<span class="help">{t`Only the owner can change this.`}</span>{/if}
    {/if}
  </div>
  {#if form.role === 'user'}
    <fieldset class="grow col" style="margin-top: 12px"><legend>{t`Files this user can open`}</legend>
      <div class="folders">
        {#each folders as f, i (f)}
          <div class="row"><input class="grow" type="text" bind:value={f.path} placeholder="/mnt/..." aria-label={t`Folder`} spellcheck="false" />
            <select bind:value={f.write} aria-label={t`Access`}><option value={false}>{t`Read only`}</option><option value={true}>{t`Read and write`}</option></select>
            <button type="button" class="mini" onclick={() => folders.splice(i, 1)}>{t`Remove`}</button></div>
        {:else}<p class="muted">{t`None. This user can't open any files.`}</p>{/each}
      </div>
      <div><button type="button" onclick={() => folders.push({ path: '', write: false })}>{t`Add folder`}</button></div>
    </fieldset>
    <label class="check"><input type="checkbox" bind:checked={form.runApps} />{t`Can start, stop and restart apps`}</label>
    <label class="check" style="margin-top: 6px"><input type="checkbox" bind:checked={form.agents} />{t`Can use agents, in the sandbox only`}</label>
  {:else}<p class="muted" style="margin-top: 12px">{t`Has full control of the server, including its files and a terminal.`}</p><span class="grow"></span>{/if}
  <div class="row end" style="margin-top: 12px"><button class="default" disabled={busy}>{t`OK`}</button><button type="button" onclick={() => close(win)}>{t`Cancel`}</button></div>
</form>

<style>
  .folders { flex: 1; min-height: 60px; overflow: auto; display: flex; flex-direction: column; gap: 5px; margin-bottom: 8px; }
  .folders select { width: 112px; } .mini { min-width: 0; padding: 3px 8px; }
</style>
