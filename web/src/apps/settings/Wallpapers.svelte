<script lang="ts">
  // The wallpaper list in Settings > Appearance.
  import { t } from '../../lib/i18n'
  import { api, get, post, q } from '../../lib/api'
  import { confirm, showError } from '../../lib/dialogs.svelte'
  import { bytes } from '../../lib/format'
  import { canBeWallpaper, isVideo, sendFile } from '../../lib/media'
  import { isAdmin, session } from '../../lib/session.svelte'
  import { server } from '../../lib/state.svelte'
  import type { Settings, Shelved } from '../../lib/types'
  import { open } from '../../lib/windows/wm.svelte'
  let { form = $bindable(), id }: { form: Settings; id: number } = $props()

  let list = $state<Shelved[]>([])
  let busy = $state('')
  let input = $state<HTMLInputElement>()
  const load = async () => void (list = await get<Shelved[]>('/wallpapers'))
  load().catch(showError)
  const video = $derived(isVideo(form.wallpaper))

  async function add(fn: () => Promise<Shelved>) {
    try {
      const w = await fn()
      await load()
      form.wallpaper = w.name
    } catch (e) {
      showError(e, t`Wallpaper`)
    }
    busy = ''
  }
  function upload(f: File | undefined) {
    if (!f) return
    if (!canBeWallpaper(f.name)) return void showError(t`Wallpapers can be PNG, JPG, GIF, WebP, AVIF, BMP, SVG, MP4 or WebM files.`, t`Wallpaper`)
    busy = t`Uploading...`
    add(() => sendFile<Shelved>('/wallpapers?name=' + q(f.name), f, (n) => (busy = t`Uploading ${Math.floor((n / (f.size || 1)) * 100)}%`)))
  }
  const fromServer = () => open('picker', { ok: canBeWallpaper, done: (path: string) => {
    busy = t`Copying...`
    add(() => post<Shelved>('/wallpapers/copy', { path }))
  } }, { title: t`Choose a Wallpaper` })

  async function remove() {
    const n = form.wallpaper
    if (!(await confirm(t`Delete ${n} from your wallpapers?`, t`Wallpaper`, t`Delete`))) return
    try {
      await api('DELETE', '/wallpapers/' + q(n))
      if (server.settings?.wallpaper === n) server.settings.wallpaper = ''
      form.wallpaper = ''
      await load()
    } catch (e) {
      showError(e, t`Wallpaper`)
    }
  }
</script>

<fieldset><legend>{t`Wallpaper`}</legend>
  <div class="cols">
    <div class="sunken papers" role="listbox" aria-label={t`Wallpaper`}>
      <button role="option" aria-selected={!form.wallpaper} class={{ sel: !form.wallpaper }} onclick={() => (form.wallpaper = '')}>{t`(None)`}</button>
      {#each list as w (w.name)}<button role="option" aria-selected={form.wallpaper === w.name} class={{ sel: form.wallpaper === w.name }} title="{w.name} ({bytes(w.size)})" onclick={() => (form.wallpaper = w.name)}>{w.name}</button>{/each}
    </div>
    <div class="col side">
      <button disabled={!!busy} onclick={() => input?.click()}>{t`Upload...`}</button>
      {#if isAdmin() || session.user?.folders.length}<button disabled={!!busy} onclick={fromServer}>{t`From server...`}</button>{/if}
      <button disabled={!form.wallpaper || !!busy} onclick={remove}>{t`Delete...`}</button>
    </div>
  </div>
  <div class="row wrap" style="margin-top: 8px">
    <label for="f{id}">{t`Position:`}</label>
    <select id="f{id}" bind:value={form.wallpaperFit} disabled={!form.wallpaper}>
      <option value="fill">{t`Fill`}</option><option value="fit">{t`Fit`}</option><option value="stretch">{t`Stretch`}</option><option value="centre">{t`Centre`}</option>{#if !video}<option value="tile">{t`Tile`}</option>{/if}
    </select>
    {#if video}<label class="check"><input type="checkbox" bind:checked={form.wallpaperSound} />{t`Play sound`}</label>{/if}
    <span class="muted grow">{busy || (list.length ? '' : t`Pictures, animated GIFs, and MP4 or WebM videos.`)}</span>
  </div>
  <input bind:this={input} type="file" hidden accept="image/*,video/mp4,video/webm" onchange={(e) => (upload(e.currentTarget.files?.[0]), (e.currentTarget.value = ''))} />
</fieldset>

<style>
  .cols { display: flex; gap: 8px; }
  .papers { flex: 1; min-width: 0; height: 90px; overflow: auto; padding: 2px; }
  .papers button, .papers button:not(:disabled):active { display: block; width: 100%; min-height: 16px; padding: 1px 4px; text-align: left; background: none; box-shadow: none; overflow: hidden; text-overflow: ellipsis; }
  .papers button.sel { background: var(--select); color: var(--select-text); }
  .side { gap: 5px; }
</style>
