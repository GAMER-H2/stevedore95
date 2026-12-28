<script lang="ts">
  // A small "Open" dialog for choosing one file on the server, or, with folder, a file or a whole folder.
  import { t } from '../../lib/i18n'
  import { get, q } from '../../lib/api'
  import { basename, bytes, join, parent } from '../../lib/format'
  import { kindOf } from '../../lib/media'
  import { isAdmin, session } from '../../lib/session.svelte'
  import type { FileEntry, Listing } from '../../lib/types'
  import { close, type Win } from '../../lib/windows/wm.svelte'
  import Icon from '../../ui/Icon.svelte'
  let { win, ok, done, folder }: { win: Win; ok: (name: string) => boolean; done: (path: string) => void; folder?: string } = $props()

  const shared = isAdmin() ? null : (session.user?.folders ?? []).map((f) => f.path)
  const KEY = 's95-picker'
  // svelte-ignore state_referenced_locally
  let path = $state(shared ? '' : (localStorage.getItem(KEY) ?? '/'))
  let files = $state<FileEntry[] | null>(null)
  let error = $state('')
  let picked = $state('')
  const top = $derived(shared ? !path : path === '/')

  $effect(() => {
    const p = path
    let live = true
    files = null
    error = picked = ''
    if (!p) return
    get<Listing>('/files?path=' + q(p)).then((l) => {
      if (!live) return
      files = l.entries.filter((e) => !e.name.startsWith('.') && (e.dir || ok(e.name)))
        .sort((a, b) => Number(b.dir) - Number(a.dir) || a.name.localeCompare(b.name, undefined, { numeric: true, sensitivity: 'base' }))
      if (!shared) localStorage.setItem(KEY, p)
    }, (e) => {
      if (!live) return
      if (p !== '/' && !shared) path = '/' // the remembered folder may be gone
      else error = e.message
    })
    return () => void (live = false)
  })
  const up = () => (path = shared?.includes(path) ? '' : parent(path))
  const go = (e: FileEntry) => (e.dir ? (path = join(path, e.name)) : finish(e.name))
  function finish(name: string) {
    done(join(path, name))
    close(win)
  }
  function whole() {
    done(path)
    close(win)
  }
  const chosen = $derived(files?.find((f) => f.name === picked))
</script>

<div class="col pick">
  <div class="row"><button class="tool" disabled={top} onclick={up}><Icon name="up" />{t`Up`}</button><span class="grow where" title={path}>{path || t`Shared folders`}</span></div>
  <div class="sunken list">
    {#if error}<p>{error}</p>
    {:else if shared && !path}
      {#each shared as f (f)}<button ondblclick={() => (path = f)} onclick={(e) => e.detail === 0 && (path = f)} onpointerup={(e) => e.pointerType === 'touch' && (path = f)}><Icon name="folder" /><span>{basename(f)}</span></button>{/each}
    {:else if !files}<p>{t`Loading...`}</p>
    {:else}
      {#each files as f (f.name)}
        <button class={{ sel: picked === f.name }} title={f.dir ? f.name : `${f.name} (${bytes(f.size)})`} onclick={() => (picked = f.name)} ondblclick={() => go(f)} onkeydown={(e) => e.key === 'Enter' && (e.preventDefault(), go(f))}
          onpointerup={(e) => e.pointerType === 'touch' && f.dir && go(f)}><Icon name={f.dir ? 'folder' : kindOf(f.name) === 'audio' ? 'sound' : 'picture'} /><span>{f.name}</span></button>
      {:else}<p class="muted">{t`There is nothing suitable in this folder.`}</p>{/each}
    {/if}
  </div>
  <div class="row end">{#if folder}<button disabled={!files?.some((f) => !f.dir)} onclick={whole}>{folder}</button><span class="grow"></span>{/if}<button class="default" disabled={!chosen} onclick={() => chosen && go(chosen)}>{t`Open`}</button><button onclick={() => close(win)}>{t`Cancel`}</button></div>
</div>

<style>
  .pick { flex: 1; padding: 8px; gap: 8px; }
  .where { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; direction: rtl; text-align: left; unicode-bidi: plaintext; }
  .list { flex: 1; min-height: 0; overflow: auto; padding: 3px; } .list p { padding: 4px; }
  .list button, .list button:not(:disabled):active { width: 100%; min-height: 18px; justify-content: flex-start; padding: 1px 4px; background: none; box-shadow: none; }
  .list button.sel { background: var(--select); color: var(--select-text); } .list span { overflow: hidden; text-overflow: ellipsis; }
</style>
