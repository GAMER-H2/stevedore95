<script lang="ts">
  // "Browse for Folder": picks one folder on the server.
  import { t } from '../../lib/i18n'
  import { get, post, q } from '../../lib/api'
  import { prompt, showError } from '../../lib/dialogs.svelte'
  import { join, parent } from '../../lib/format'
  import type { Listing } from '../../lib/types'
  import { close, type Win } from '../../lib/windows/wm.svelte'
  import Icon from '../../ui/Icon.svelte'
  let { win, done, start }: { win: Win; done: (path: string) => void; start: string } = $props()
  // svelte-ignore state_referenced_locally
  let path = $state(start.startsWith('/') ? start.replace(/(.)\/+$/, '$1') : '/')
  let folders = $state<string[] | null>(null)
  let error = $state('')
  let turn = $state(0)
  let tries = 0

  $effect(() => {
    const p = path
    void turn
    let live = true
    folders = null
    error = ''
    get<Listing>('/files?path=' + q(p)).then((l) => {
      if (live) folders = l.entries.filter((e) => e.dir && !e.name.startsWith('.')).map((e) => e.name).sort((a, b) => a.localeCompare(b, undefined, { numeric: true, sensitivity: 'base' }))
    }, (e) => {
      if (!live) return
      if (p !== '/' && !tries++) path = parent(p) // a folder that doesn't exist yet was typed before
      else error = e.message
    })
    return () => void (live = false)
  })
  async function make() {
    const name = await prompt(t`Name of the new folder:`, t`New Folder`, t`New Folder`)
    if (!name) return
    try {
      await post('/files/mkdir', { path, name })
      path = join(path, name)
    } catch (e) {
      showError(e, t`New Folder`)
    }
    turn++
  }
  function ok() {
    done(path)
    close(win)
  }
</script>

<div class="body col">
  <div class="row"><button class="tool" disabled={path === '/'} onclick={() => (path = parent(path))}><Icon name="up" />{t`Up`}</button><input class="grow" type="text" value={path} onchange={(e) => (path = e.currentTarget.value || '/')} aria-label={t`Folder`} spellcheck="false" /></div>
  <div class="sunken grow pick">
    {#if error}<p>{error}</p>{:else if !folders}<p>{t`Loading...`}</p>
    {:else}{#each folders as f (f)}<button class="tool" onclick={() => (path = join(path, f))}><Icon name="folder" />{f}</button>{:else}<p class="muted">{t`No folders in here.`}</p>{/each}{/if}
  </div>
  <div class="row"><button onclick={make}>{t`New folder...`}</button><span class="grow"></span><button class="default" disabled={!folders} onclick={ok}>{t`OK`}</button><button onclick={() => close(win)}>{t`Cancel`}</button></div>
</div>

<style>
  .body { gap: 8px; } .pick { overflow: auto; padding: 3px; } .pick p { padding: 4px; }
  .pick button, .pick button:not(:disabled):active { width: 100%; justify-content: flex-start; padding: 2px 4px; background: none; }
</style>
