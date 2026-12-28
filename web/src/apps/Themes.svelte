<script lang="ts">
  // Settings > Theme. The choice is applied with the rest of the settings.
  import { t } from '../lib/i18n'
  import { api, get, q } from '../lib/api'
  import { confirm, showError } from '../lib/dialogs.svelte'
  import { follow } from '../lib/jobs.svelte'
  import { aboutOf, nameOf } from '../lib/programs'
  import { isAdmin } from '../lib/session.svelte'
  import { refreshApps, server } from '../lib/state.svelte'
  import { backgroundFor, pickTheme } from '../lib/themes'
  import type { JobView, Settings, ThemeView } from '../lib/types'
  import { open, openOnce } from '../lib/wm.svelte'
  import Icon from '../ui/Icon.svelte'
  import preview95 from '../ui/preview-95.png'
  let { form }: { form: Settings } = $props()

  interface Row { id: string; name: string; about: string; preview: string; background: string; from?: ThemeView }
  const own: Row = { id: '', name: 'Windows 95', about: t`The look Stevedore95 was made for.`, preview: preview95, background: '#008080' }
  let list = $state<Row[]>([own])
  const load = () => get<ThemeView[]>('/themes').then((all) => (list = [own, ...all.map((v) => ({ id: v.id, name: nameOf(v), about: aboutOf(v), preview: v.preview, background: v.background, from: v }))]), (e) => showError(e, t`Theme`))
  const added = $derived(server.programs.filter((p) => p.theme).map((p) => `${p.id} ${p.installed}`).join())
  $effect(() => {
    void added
    load()
  })
  const now = $derived(list.find((r) => r.id === form.theme) ?? own)

  function pick(r: Row) {
    form.background = backgroundFor(form.background, now.background, r.background)
    form.theme = r.id
  }
  async function remove(r: Row) {
    if (!(await confirm(t`Remove the theme ${r.name}? Everyone who uses it gets Windows 95 back.`, t`Remove Theme`, t`Remove`))) return
    try {
      if (server.settings!.theme === r.id) await pickTheme('', own.background)
      if (form.theme === r.id) pick(own)
      if (await follow(await api<JobView>('DELETE', `/programs/${q(r.id)}`))) await refreshApps()
    } catch (e) {
      showError(e, r.name)
    }
  }
</script>

<div class="themes" role="radiogroup" aria-label={t`Theme`}>
  {#each list as r (r.id)}
    <button class={['theme', { sel: r === now }]} role="radio" aria-checked={r === now} onclick={() => pick(r)}>
      <span class="pic sunken">{#if r.preview}<img src={r.preview} alt="" draggable="false" />{:else}<Icon name="desktop" size={32} />{/if}</span><span class="name">{r.name}</span>
    </button>
  {/each}
</div>
<fieldset><legend>{now.name}</legend>
  <div class="selectable">{now.about}{#if now.from && !now.from.builtin}<p class="muted">{t`Version ${now.from.version}`}{#if now.from.author}<br />{t`By ${now.from.author}`}{/if}</p>{/if}</div>
</fieldset>
{#if isAdmin()}
  <div class="row wrap"><button onclick={() => openOnce('installer')}><Icon name="installer" />{t`Install theme...`}</button><span class="grow"></span>
    {#if now.from && !now.from.builtin}<button onclick={() => open('installer', { source: now.from!.source, now: true })}>{t`Look for a New Version`}</button><button onclick={() => remove(now)}>{t`Remove...`}</button>{/if}</div>
{/if}

<style>
  .themes { display: flex; flex-wrap: wrap; gap: 8px; margin-bottom: 12px; }
  .theme, .theme:not(:disabled):active { flex-direction: column; min-width: 0; width: 212px; padding: 6px; gap: 6px; background: none; box-shadow: none; }
  .pic { display: grid; place-items: center; width: 200px; height: 126px; padding: 2px; } .pic img { width: 100%; height: 100%; object-fit: cover; }
  .name { max-width: 100%; padding: 1px 4px; overflow: hidden; text-overflow: ellipsis; } .sel .name { background: var(--select); color: var(--select-text); }
  fieldset div { min-height: 28px; } fieldset p { margin: 6px 0 0; }
</style>
