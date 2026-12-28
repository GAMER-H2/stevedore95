<script lang="ts">
  // Shares a folder, or changes how it is shared.
  import { t } from '../../lib/i18n'
  import { put } from '../../lib/api'
  import { confirm, showError } from '../../lib/dialogs.svelte'
  import { basename } from '../../lib/format'
  import type { ShareView } from '../../lib/types'
  import { close, type Win } from '../../lib/windows/wm.svelte'
  import PathInput from '../../ui/PathInput.svelte'
  let { win, share, path = '', done }: { win: Win; share?: ShareView; path?: string; done?: () => void } = $props()
  const title = (p: string) => (p === '/' ? t`Whole server` : basename(p).replace(/[^\p{L}\p{N}_ .-]/gu, ' ').trim().slice(0, 40))
  // svelte-ignore state_referenced_locally
  let form = $state({ name: share?.name ?? (path ? title(path) : ''), path: share?.path ?? path, readOnly: share?.readOnly ?? path === '/', guest: share?.guest ?? '' })
  // svelte-ignore state_referenced_locally
  let named = !!share
  let busy = $state(false)
  const whole = $derived(form.path.trim() === '/')
  function suggest(p: string) {
    form.path = p
    if (!named) form.name = title(p)
    if (p === '/' && !share) form.readOnly = true
  }
  async function save(e: SubmitEvent) {
    e.preventDefault()
    if (whole && !form.readOnly && !(await confirm(t`Allow admins to change the whole system from other computers?\n\nDeleting the wrong file could stop the server from working.`, t`Share the Whole Server`, t`Allow`, 'warning'))) return
    busy = true
    try {
      await put('/shares', { ...form, path: form.path.trim(), name: form.name.trim(), old: share?.name ?? '' })
      done?.()
      close(win)
    } catch (err) {
      showError(err, t`File Sharing`)
    }
    busy = false
  }
</script>

<form class="body col" onsubmit={save}>
  <div class="form">
    <label for="p{win.id}">{t`Folder:`}</label><PathInput id="p{win.id}" bind:value={() => form.path, suggest} />
    <span></span><span><button type="button" disabled={whole} onclick={() => suggest('/')}>{t`Whole server`}</button></span>
    <label for="n{win.id}">{t`Name:`}</label><input id="n{win.id}" type="text" bind:value={form.name} oninput={() => (named = true)} maxlength="40" required />
  </div>
  <fieldset style="margin-top: 12px"><legend>{t`Access`}</legend>
    <label class="check"><input type="radio" value="" bind:group={form.guest} />{t`Stevedore95 users, with their password`}</label>
    <label class="check"><input type="radio" value="read" bind:group={form.guest} disabled={whole} />{t`Also anyone without a password, read only`}</label>
    <label class="check"><input type="radio" value="write" bind:group={form.guest} disabled={whole} />{t`Also anyone without a password, read and write`}</label>
    <hr />
    <label class="check"><input type="checkbox" bind:checked={form.readOnly} />{t`Nobody can change files from other computers`}</label>
  </fieldset>
  {#if whole}<p class="muted">{t`Only admins can open this one.`}</p>
  {:else if form.guest}<p class="muted">{t`Anyone who can reach this server can then open the folder. Recent versions of Windows refuse shared folders without a password unless that is changed on the computer.`}</p>
  {:else}<p class="muted">{t`Admins get access. Limited users get it if they were given this folder, or one above it, in Settings, under Accounts.`}</p>{/if}
  <span class="grow"></span>
  <div class="row end"><button class="default" disabled={busy}>{t`OK`}</button><button type="button" onclick={() => close(win)}>{t`Cancel`}</button></div>
</form>

<style>label.check { margin: 4px 0; }</style>
