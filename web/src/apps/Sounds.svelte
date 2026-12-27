<script lang="ts">
  // Settings > Sounds.
  import { api, get, post, q } from '../lib/api'
  import { confirm, showError } from '../lib/dialogs.svelte'
  import { bytes } from '../lib/format'
  import { canBeSound, sendFile } from '../lib/media'
  import { isAdmin } from '../lib/session.svelte'
  import { events, forget, playFile } from '../lib/sounds.svelte'
  import { server } from '../lib/state.svelte'
  import type { Settings, Shelved } from '../lib/types'
  import { open } from '../lib/wm.svelte'
  import Icon from '../ui/Icon.svelte'
  let { form = $bindable(), id }: { form: Settings; id: number } = $props()

  type Changed = Pick<Settings, 'sounds'>
  let list = $state<Shelved[] | null>(null)
  let file = $state('')
  let busy = $state('')
  let input = $state<HTMLInputElement>()
  const load = async () => {
    list = await get<Shelved[]>('/sounds')
    if (!list.some((f) => f.name === file)) file = ''
  }
  load().catch(showError)

  const test = async (name: string) => (await playFile(name, form.volume)) || showError(`Your browser can't play ${name}.`, 'Sounds')
  /** Runs changes one by one, and shows what they did even if a later one fails. */
  async function change(...steps: (() => Promise<Changed>)[]) {
    try {
      for (const step of steps) {
        const r = await step()
        if (server.settings) server.settings.sounds = r.sounds
      }
    } catch (e) {
      showError(e, 'Sounds')
    }
    forget()
    busy = ''
    await load().catch(showError)
  }
  function upload(files: File[]) {
    const good = files.filter((f) => canBeSound(f.name))
    if (!good.length) return void (files.length && showError('Sounds can be WAV, MP3, OGG, Opus, FLAC, M4A or AAC files.', 'Sounds'))
    busy = 'Uploading...'
    change(...good.map((f) => () => sendFile<Changed>('/sounds?name=' + q(f.name), f, () => {})))
  }
  const fromServer = () => open('picker', { ok: canBeSound, folder: 'Add whole folder', done: (path: string) => {
    busy = 'Copying...'
    change(() => post<Changed>('/sounds/copy', { path }))
  } }, { title: 'Add Sounds', icon: 'sound' })
  async function remove() {
    const n = file
    if (await confirm(`Delete ${n}?\n\nEvents that use it become silent, for all users.`, 'Sounds', 'Delete')) change(() => api<Changed>('DELETE', '/sounds/' + q(n)))
  }
</script>

<fieldset><legend>Volume</legend>
  <div class="row"><Icon name="sound" /><input type="range" class="grow" min="1" max="100" aria-label="Volume" disabled={form.mute} bind:value={form.volume} /><span class="pct">{form.volume}%</span>
    <label class="check"><input type="checkbox" bind:checked={form.mute} />Mute system sounds</label></div>
</fieldset>
{#if isAdmin()}
  <fieldset><legend>Sound for each event, for all users</legend>
    <div class="evts">
      {#each events as [event, label] (event)}
        {const name = $derived(form.sounds?.[event] ?? '')}
        <label for="{event}{id}">{label}:</label>
        <select id="{event}{id}" disabled={!list?.length} bind:value={() => name, (v) => (form.sounds = { ...form.sounds, [event]: v })}>
          <option value="">(None)</option>{#each list ?? [] as f (f.name)}<option value={f.name}>{f.name}</option>{/each}
        </select>
        <button class="play" disabled={!name} aria-label="Play {label}" title="Play" onclick={() => test(name)}><svg class="px" width="6" height="9"><path d="M0 0l6 4.5L0 9z" fill="currentColor" /></svg></button>
      {/each}
    </div></fieldset>
  <fieldset><legend>Sound files</legend>
    <div class="cols">
      <div class="sunken files" role="listbox" aria-label="Sound files">
        {#each list ?? [] as f (f.name)}<button role="option" aria-selected={file === f.name} class={{ sel: file === f.name }} title="{f.name} ({bytes(f.size)})" onclick={() => (file = f.name)} ondblclick={() => test(f.name)}>{f.name}</button>
        {:else}<p class="muted">{list ? 'No sounds yet. Add your own files; ones with the classic Windows names, such as DING or CHIMES, are matched to events for you.' : 'Loading...'}</p>{/each}
      </div>
      <div class="col side">
        <button disabled={!!busy} onclick={() => input?.click()}>Upload...</button>
        <button disabled={!!busy} onclick={fromServer}>From server...</button>
        <button disabled={!file || !!busy} onclick={remove}>Delete</button>
      </div>
    </div>
    {#if busy}<p class="muted" style="margin: 6px 0 0">{busy}</p>{/if}
    <input bind:this={input} type="file" hidden multiple accept="audio/*" onchange={(e) => (upload([...(e.currentTarget.files ?? [])]), (e.currentTarget.value = ''))} />
  </fieldset>
{:else}<p class="muted">An admin chooses the sounds. The volume is only for you.</p>{/if}

<style>
  .pct { min-width: 32px; } .check { margin-left: 8px; }
  .evts { display: grid; grid-template-columns: max-content minmax(0, 1fr) max-content; gap: 4px 8px; align-items: center; }
  .play, .play:not(:disabled):active { min-width: 0; min-height: 0; width: 23px; height: 21px; padding: 0; }
  .cols { display: flex; gap: 8px; } .side { gap: 5px; }
  .files { flex: 1; min-width: 0; height: 92px; overflow: auto; padding: 2px; } .files p { padding: 4px; margin: 0; }
  .files button, .files button:not(:disabled):active { display: block; width: 100%; min-height: 16px; padding: 1px 4px; text-align: left; background: none; box-shadow: none; overflow: hidden; text-overflow: ellipsis; }
  .files button.sel { background: var(--select); color: #fff; }
</style>
