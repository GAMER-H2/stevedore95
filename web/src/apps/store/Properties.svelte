<script lang="ts">
  // The Properties of a Docker app: its icon on the desktop, and what is in its compose file.
  import { t, tr } from '../../lib/i18n'
  import { containerAction, editStack, logs, shell, stackOf } from '../../lib/actions'
  import { get, put, q } from '../../lib/api'
  import { showError } from '../../lib/dialogs.svelte'
  import { follow } from '../../lib/jobs.svelte'
  import { refreshApps, server } from '../../lib/state.svelte'
  import type { AppSetup, JobView, Shortcut, WebPage } from '../../lib/types'
  import { close, type Win } from '../../lib/windows/wm.svelte'
  import AppIcon from '../../ui/AppIcon.svelte'
  import AppForm from './AppForm.svelte'
  import WebPages, { type Row } from './WebPages.svelte'
  interface Now { autostart: boolean; containers: number; setup: AppSetup | null; why?: string; networks: string[]; stamp: string; found: WebPage[]; shortcut: Shortcut }
  let { win, name }: { win: Win; name: string } = $props()
  const c = $derived(server.containers.find((x) => x.name === name))
  const stack = $derived(c && stackOf(c))
  // svelte-ignore state_referenced_locally
  let form = $state({ title: c?.title ?? '', icon: c?.icon ?? '', hidden: c?.hidden ?? false, open: c?.open ?? '' })
  // svelte-ignore state_referenced_locally
  const start = { ...form }
  let now = $state<Now | null>(null)
  let setup = $state<AppSetup | null>(null)
  let autostart = $state(false)
  let page = $state('')
  let pages = $state<Row[]>([])
  let error = $state('')
  let busy = $state(false)
  let tab = $state<'general' | 'pages' | 'network' | 'folders' | 'variables' | 'advanced'>('general')
  const tabs = $derived([['general', t`General`], ...(now ? [['pages', t`Web pages`]] : []), ...(setup ? [['network', t`Network`], ['folders', t`Folders`], ['variables', t`Variables`], ['advanced', t`Advanced`]] : [])] as [typeof tab, string][])

  // svelte-ignore state_referenced_locally
  const at = `/apps/${q(name)}/`
  // svelte-ignore state_referenced_locally
  if (c) get<Now>(at + 'setup').then((x) => ((now = x), (setup = x.setup && structuredClone(x.setup)), (autostart = x.autostart), readPages(x)), (e) => (error = e.message))

  function readPages({ found, shortcut }: Now) {
    const own = shortcut.pages ?? [], standard = shortcut.page || (found.some((p) => p.key === 'main') ? 'main' : (c?.page ?? 'main'))
    // Those that were changed or are the default are here as well while the app is stopped.
    const keys = new Set(['main', ...found.map((p) => p.key), ...own.map((p) => p.key), standard])
    pages = [...keys].map((key) => ({ key, name: '', url: '', hidden: false, ...own.find((p) => p.key === key), found: found.find((p) => p.key === key) }))
    page = standard
    before = JSON.stringify(kept())
  }
  /** What is stored of the pages: only changes, so that everything else follows the app. */
  const kept = () => ({
    page: page === 'main' ? '' : page,
    pages: pages.map(({ key, name, url, hidden }) => ({ key, name: name.trim(), url: url.trim(), hidden })).filter((p) => (p.key.startsWith('own') ? p.url : p.name || p.url || p.hidden)),
  })
  let before = ''

  async function save() {
    busy = true
    try {
      if (now && (JSON.stringify(form) !== JSON.stringify(start) || JSON.stringify(kept()) !== before)) {
        // Store only what was changed, so app updates can still bring a new name or icon.
        const keep = (k: 'title' | 'icon') => (form[k] === start[k] ? now!.shortcut[k] : form[k].trim())
        await put('/shortcuts/' + q(name), { title: keep('title'), icon: keep('icon'), hidden: form.hidden, open: form.open, ...kept() })
      }
      if (now && autostart !== now.autostart) {
        now.stamp = (await put<{ stamp: string }>(at + 'autostart', { on: autostart, stamp: now.stamp })).stamp
        now.autostart = autostart
      }
      if (now && setup && JSON.stringify(setup) !== JSON.stringify(now.setup)) {
        const job = await put<JobView | null>(at + 'setup', { setup, stamp: now.stamp })
        if (job && !(await follow(job))) {
          now.stamp = (await get<Now>(at + 'setup')).stamp // the old settings are back
          await refreshApps()
          return void (busy = false)
        }
      }
      await refreshApps()
      close(win)
    } catch (e) {
      showError(e, name)
    }
    busy = false
  }
  /** Takes back what was changed in the first tab, and leaves the web pages alone. */
  async function reset() {
    await put('/shortcuts/' + q(name), { page: now?.shortcut.page, pages: now?.shortcut.pages }).then(refreshApps).then(() => close(win), showError)
  }
</script>

{#if c}
  <div class="all col">
    {#if tabs.length > 1}<div class="tabs">{#each tabs as [id, label] (id)}<button class={{ sel: tab === id }} onclick={() => (tab = id)}>{label}</button>{/each}</div>{/if}
    <div class="panel body">
      {#if tab === 'general'}
        <div class="row head"><AppIcon src={c.icon} size={32} /><div class="grow"><b>{c.title}</b><br />{c.status}</div></div>
        <fieldset>
          <legend>{t`Shortcut`}</legend>
          <div class="form">
            <label for="t{win.id}">{t`Name:`}</label><input id="t{win.id}" type="text" bind:value={form.title} />
            <label for="i{win.id}">{t`Icon:`}</label><input id="i{win.id}" type="text" bind:value={form.icon} placeholder={t`jellyfin, or https://...`} />
            <label for="o{win.id}">{t`Opens in:`}</label><select id="o{win.id}" bind:value={form.open}>
              <option value="">{server.settings?.appWindows ? t`As in Settings (window)` : t`As in Settings (browser tab)`}</option>
              <option value="window">{t`A window on the desktop`}</option><option value="tab">{t`A new browser tab`}</option></select>
            <span></span><div class="row"><label class="check grow"><input type="checkbox" bind:checked={form.hidden} />{t`Hide from the desktop`}</label><button class="mini" disabled={!now} title={t`Takes back what was changed in this box`} onclick={reset}>{t`Defaults`}</button></div>
          </div>
        </fieldset>
        <fieldset>
          <legend>{t`Container`}</legend>
          <label class="check start"><input type="checkbox" bind:checked={autostart} disabled={!now} />{now && now.containers > 1 ? t`Start with the server (all ${now.containers} containers of the app)` : t`Start with the server`}</label>
          <div class="form selectable">
            <span>{t`Container:`}</span><span class="cut">{c.name}</span>
            <span>{t`Image:`}</span><span class="cut" title={c.image}>{c.image}</span>
            <span>{t`App:`}</span><span class="cut">{stack ? `${stack.name} (${stack.dir})` : t`not a compose app`}</span>
            <span>{t`Ports:`}</span><span>{c.ports.join(', ') || t`none`}</span>
          </div>
          {#if error || now?.why}<p class="muted">{error || tr(now!.why!)}</p>{/if}
        </fieldset>
        <div class="row wrap">
          <button onclick={() => containerAction(c, c.state === 'running' ? 'stop' : 'start')}>{c.state === 'running' ? t`Stop` : t`Start`}</button>
          <button onclick={() => logs(c)}>{t`Log`}</button>
          <button disabled={c.state !== 'running'} onclick={() => shell(c)}>{t`Terminal`}</button>
          <button disabled={!stack?.managed} onclick={() => stack && editStack(stack.name)}>{t`Compose`}</button>
        </div>
      {:else if tab === 'pages'}<WebPages {c} bind:page bind:pages />
      {:else if setup && now}<AppForm id={win.id} part={tab} bind:setup networks={now.networks} dir={stack?.dir} />{/if}
    </div>
    <div class="row end foot"><button class="default" disabled={busy || !now} onclick={save}>{t`OK`}</button><button onclick={() => close(win)}>{t`Cancel`}</button></div>
  </div>
{:else}
  <p class="body">{t`This container no longer exists.`}</p>
{/if}

<style>
  .head { gap: 12px; margin-bottom: 10px; } .start { margin-bottom: 9px; } p { margin: 8px 0 0; } .foot { margin-top: 6px; }
  .cut { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
</style>
