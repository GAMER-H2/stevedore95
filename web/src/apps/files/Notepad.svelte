<script lang="ts">
  // Notepad. Everybody who has the same file open writes in the same text (lib/texts.svelte.ts). Large files and those
  // that aren't text can only be looked at, a part at a time.
  import { t } from '../../lib/i18n'
  import { choose, confirm, prompt, showError } from '../../lib/dialogs.svelte'
  import { changed } from '../../lib/files.svelte'
  import { basename, bytes, parent } from '../../lib/format'
  import { loadPeople } from '../../lib/messages.svelte'
  import { readText } from '../../lib/opening'
  import { SharedText, type Unsent } from '../../lib/texts.svelte'
  import type { TextFile } from '../../lib/types'
  import { close, type Win } from '../../lib/windows/wm.svelte'
  import type EditorView from '../../ui/Editor.svelte'
  import Icon from '../../ui/Icon.svelte'
  import LazyEditor from '../../ui/LazyEditor.svelte'
  import People from './People.svelte'
  type Editor = ReturnType<typeof EditorView>
  let { win, path: from, part: first, id, dir = '/', draft, unsent, at: place }: {
    win: Win; path?: string; /** A file that can't be edited. */ part?: TextFile; /** Of a text that was open before. */ id?: string; /** For a new file that has no path yet. */ dir?: string
    /** What a new one begins with. */ draft?: string; unsent?: Unsent; at?: number[]
  } = $props()
  // svelte-ignore state_referenced_locally
  let file = $state<TextFile | undefined>(first)
  // svelte-ignore state_referenced_locally
  const text = first ? null : new SharedText({ id, path: from, text: draft, unsent })
  // svelte-ignore state_referenced_locally
  const lastly = place
  const part = $derived(file?.part)
  const parts = $derived(part ? Math.max(1, Math.ceil(part.size / part.step)) : 1), at = $derived(part ? part.at / part.step : 0)
  const path = $derived(text ? text.path : file!.path), encoding = $derived(text ? text.encoding : file!.encoding)
  const dirty = $derived(!!text && (text.dirty || text.ahead))
  const name = $derived(path || t`Untitled`)
  let saving = $state(false)
  let editor = $state<Editor>()
  if (text) loadPeople().catch(() => {}) // for the colours of their names

  // svelte-ignore state_referenced_locally
  win.keep = () => (text ? { id: text.id || undefined, path: text.path || undefined, dir, unsent: text.unsent?.() ?? (text.start ? undefined : unsent), draft: text.start ? undefined : draft, at: editor?.where?.() ?? lastly } : { part: { path, content: '', version: '', part } })
  // svelte-ignore state_referenced_locally
  win.closed = () => text?.leave()
  // svelte-ignore state_referenced_locally
  if (file && !file.content && file.part) void reload()
  $effect(() => {
    win.title = `${dirty ? '*' : ''}${path ? basename(path) : t`Untitled`} - ${t`Notepad`}`
    win.beforeClose = async () => {
      // While others have it open, or left it unsaved, the text stays with them.
      if (!dirty || text!.others.length) return true
      const b = await choose(t`The text in ${name} has changed.\n\nDo you want to save the changes?`, t`Notepad`, [t`Yes`, t`No`, t`Cancel`], 'warning')
      return b === t`No` || (b === t`Yes` && (await save()))
    }
  })
  $effect(() => () => text?.stop())

  const lost = t`The connection to the server is lost. Try again in a moment.`
  async function save(): Promise<boolean> {
    if (!text) return false
    let to = path
    if (!to) {
      const p = await prompt(t`Save as (full path):`, t`Save As`, dir === '/' ? '/' : dir + '/')
      if (!p) return false
      to = p
    }
    saving = true
    // What was just typed has to be there first.
    for (let i = 0; text.ahead && text.on && i < 100; i++) await new Promise((r) => setTimeout(r, 50))
    const error = text.ahead ? 'lost' : await text.do('save', { path: to })
    saving = false
    if (error) showError(error === 'lost' ? lost : error, t`Notepad`)
    else changed(parent(to))
    return !error
  }
  async function reload(from = part?.at) {
    if (text) {
      if (dirty && !(await confirm(text.others.length ? t`Load the file again? What isn't saved is lost, for everybody who has it open.` : t`Load the file again? What you changed is lost.`, t`Notepad`, t`Reload`, 'warning'))) return
      const error = await text.do('load')
      editor?.focus()
      return void (error && showError(error === 'lost' ? lost : error, t`Notepad`))
    }
    try {
      file = await readText(path, from)
    } catch (e) {
      showError(e, t`Notepad`)
    }
  }
  const mine = async () => {
    const error = await text!.do('mine')
    editor?.focus()
    if (error) showError(error === 'lost' ? lost : error, t`Notepad`)
  }
  let info = $state({ line: 1, col: 1, lines: 1, language: '' })
  let wrap = $state(localStorage.getItem('s95-wrap') === '1')
  $effect(() => localStorage.setItem('s95-wrap', wrap ? '1' : ''))
</script>

<div class="toolbar">
  <button class="tool" disabled={saving || !text?.write || (!dirty && !!path && !text.gone)} onclick={save}>{t`Save`}</button>
  <button class="tool" disabled={!path || (!!text && !text.write)} onclick={() => reload()}>{t`Reload`}</button>
  <button class="tool" onclick={() => editor?.find()}>{t`Find`}</button>
  <button class={['tool', { on: wrap }]} aria-pressed={wrap} onclick={() => (wrap = !wrap)}>{t`Word wrap`}</button>
  {#if part && parts > 1}
    <button class="tool" disabled={at < 1} onclick={() => reload(part.at - part.step)}>{t`Previous part`}</button>
    <button class="tool" disabled={at >= parts - 1} onclick={() => reload(part.at + part.step)}>{t`Next part`}</button>
  {/if}
  <button class="tool" onclick={() => close(win)}>{t`Exit`}</button>
  {#if text?.others.length}<span class="grow"></span><People list={text.others} />{/if}
</div>
{#if text?.conflict}
  <div class="row wrap news" role="alert"><Icon name="warning" /><span class="grow">{t`Another program changed this file.`}</span><button disabled={!text.write} onclick={() => reload()}>{t`Load the file`}</button><button disabled={!text.write} onclick={mine}>{t`Keep this text`}</button></div>
{:else if text?.gone}
  <div class="row wrap news" role="alert"><Icon name="warning" /><span class="grow">{t`This file was deleted or moved. Save to make it again.`}</span></div>
{:else if text?.error && text.start}
  <div class="row wrap news" role="alert"><Icon name="error" /><span class="grow">{text.error}</span></div>
{/if}
{#if text?.start}<LazyEditor bind:api={editor} shared={text} at={lastly} {path} label={t`Text`} {wrap} readonly={!text.write} onsave={() => (dirty || !path || text.gone) && save()} oninfo={(i) => (info = i)} />
{:else if text}<div class="sunken wait">{text.error || t`Loading...`}</div>
{:else}<LazyEditor bind:api={editor} value={file!.content} {path} label={t`Text`} {wrap} readonly oninfo={(i) => (info = i)} />{/if}
<div class="status"><span class="grow">{path || t`New file`}</span>{#if part}<span>{part.raw ? t`Raw data` : t`Read only`}, {bytes(part.size)}{parts > 1 ? `, ${at + 1} / ${parts}` : ''}</span>{:else}<span>{text?.write ? info.language : t`Read only`}</span>{/if}{#if encoding}<span>{encoding}</span>{/if}<span>{t`Line ${info.line} of ${info.lines}, column ${info.col}`}</span></div>

<style>
  .wait { flex: 1; padding: 6px; }
  .news { flex: none; padding: 3px 6px; background: var(--tip); color: var(--tip-text); border: 1px solid var(--tip-line); }
</style>
