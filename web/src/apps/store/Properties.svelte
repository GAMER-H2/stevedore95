<script lang="ts">
  import { t } from '../../lib/i18n'
  import { containerAction, editStack, logs, shell, stackOf } from '../../lib/actions'
  import { put, q } from '../../lib/api'
  import { showError } from '../../lib/dialogs.svelte'
  import { webUrl } from '../../lib/format'
  import { refreshApps, server } from '../../lib/state.svelte'
  import { close, type Win } from '../../lib/windows/wm.svelte'
  import AppIcon from '../../ui/AppIcon.svelte'
  let { win, name }: { win: Win; name: string } = $props()
  const c = $derived(server.containers.find((x) => x.name === name))
  const stack = $derived(c && stackOf(c))
  // svelte-ignore state_referenced_locally
  let form = $state({ title: c?.title ?? '', icon: c?.icon ?? '', url: c?.web?.url ?? '', hidden: c?.hidden ?? false, open: c?.open ?? '' })
  // svelte-ignore state_referenced_locally
  const start = { ...form }

  async function save() {
    try {
      // Store only what was changed, so app updates can still bring a new name or icon.
      const keep = (k: 'title' | 'icon') => (form[k].trim() === start[k] && !touched ? '' : form[k].trim())
      const touched = form.title !== start.title || form.icon !== start.icon
      await put('/shortcuts/' + q(name), { title: keep('title'), icon: keep('icon'), url: form.url.trim(), hidden: form.hidden, open: form.open })
      await refreshApps()
      close(win)
    } catch (e) {
      showError(e, name)
    }
  }
  async function reset() {
    await put('/shortcuts/' + q(name), {}).then(refreshApps).then(() => close(win), showError)
  }
</script>

{#if c}
  <div class="body col">
    <div class="row head"><AppIcon src={c.icon} size={32} /><div class="grow"><b>{c.title}</b><br />{c.status}</div></div>
    <fieldset>
      <legend>{t`Shortcut`}</legend>
      <div class="form">
        <label for="t{win.id}">{t`Name:`}</label><input id="t{win.id}" type="text" bind:value={form.title} />
        <label for="u{win.id}">{t`Web address:`}</label><input id="u{win.id}" type="text" bind:value={form.url} placeholder={webUrl({ ...c, web: c.web?.url ? undefined : c.web }, location.hostname) ?? t`none found; enter one here`} />
        <label for="i{win.id}">{t`Icon:`}</label><input id="i{win.id}" type="text" bind:value={form.icon} placeholder={t`jellyfin, or https://...`} />
        <label for="o{win.id}">{t`Opens in:`}</label><select id="o{win.id}" bind:value={form.open}>
          <option value="">{server.settings?.appWindows ? t`As in Settings (window)` : t`As in Settings (browser tab)`}</option>
          <option value="window">{t`A window on the desktop`}</option><option value="tab">{t`A new browser tab`}</option></select>
        <span></span><label class="check"><input type="checkbox" bind:checked={form.hidden} />{t`Hide from the desktop`}</label>
      </div>
    </fieldset>
    <fieldset class="grow">
      <legend>{t`Container`}</legend>
      <div class="form selectable">
        <span>{t`Container:`}</span><span class="cut">{c.name}</span>
        <span>{t`Image:`}</span><span class="cut" title={c.image}>{c.image}</span>
        <span>{t`App:`}</span><span class="cut">{stack ? `${stack.name} (${stack.dir})` : t`not a compose app`}</span>
        <span>{t`Ports:`}</span><span>{c.ports.join(', ') || t`none`}</span>
      </div>
    </fieldset>
    <div class="row wrap">
      <button onclick={() => containerAction(c, c.state === 'running' ? 'stop' : 'start')}>{c.state === 'running' ? t`Stop` : t`Start`}</button>
      <button onclick={() => logs(c)}>{t`Log`}</button>
      <button disabled={c.state !== 'running'} onclick={() => shell(c)}>{t`Terminal`}</button>
      <button disabled={!stack?.managed} onclick={() => stack && editStack(stack.name)}>{t`Compose`}</button>
    </div>
    <hr />
    <div class="row end"><button onclick={reset}>{t`Defaults`}</button><span class="grow"></span><button class="default" onclick={save}>{t`OK`}</button><button onclick={() => close(win)}>{t`Cancel`}</button></div>
  </div>
{:else}
  <p class="body">{t`This container no longer exists.`}</p>
{/if}

<style>
  .head { gap: 12px; margin-bottom: 10px; }
  .cut { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
</style>
