<script lang="ts">
  import { t } from '../../lib/i18n'
  import { put } from '../../lib/api'
  import { choose, confirm, prompt, showError } from '../../lib/dialogs.svelte'
  import { changed } from '../../lib/files.svelte'
  import { basename, bytes, parent } from '../../lib/format'
  import { readText } from '../../lib/opening'
  import type { TextFile } from '../../lib/types'
  import { close, type Win } from '../../lib/windows/wm.svelte'
  import type EditorView from '../../ui/Editor.svelte'
  import LazyEditor from '../../ui/LazyEditor.svelte'
  type Editor = ReturnType<typeof EditorView>
  /** dir is set for a new file that has no path yet. */
  let { win, file, dir = '/', draft }: { win: Win; file?: TextFile; dir?: string; draft?: string } = $props()
  // svelte-ignore state_referenced_locally
  let doc = $state<TextFile>(file ?? { path: '', content: '', version: '' })
  // svelte-ignore state_referenced_locally
  let text = $state(draft ?? doc.content)
  let saving = $state(false)
  /** Large files and those that aren't text can only be looked at, a part at a time. */
  const part = $derived(doc.part)
  const parts = $derived(part ? Math.max(1, Math.ceil(part.size / part.step)) : 1), at = $derived(part ? part.at / part.step : 0)
  const dirty = $derived(!part && text !== doc.content)

  // svelte-ignore state_referenced_locally
  win.keep = () => ({ file: doc, dir, draft: text })
  $effect(() => {
    win.title = `${dirty ? '*' : ''}${doc.path ? basename(doc.path) : t`Untitled`} - ${t`Notepad`}`
    win.beforeClose = async () => {
      if (!dirty) return true
      const b = await choose(t`The text in ${doc.path || t`Untitled`} has changed.\n\nDo you want to save the changes?`, t`Notepad`, [t`Yes`, t`No`, t`Cancel`], 'warning')
      return b === t`No` || (b === t`Yes` && (await save()))
    }
  })

  async function save(): Promise<boolean> {
    let path = doc.path
    if (!path) {
      const p = await prompt(t`Save as (full path):`, t`Save As`, dir === '/' ? '/' : dir + '/')
      if (!p) return false
      path = p
    }
    saving = true
    try {
      const content = text
      const saved = await put<TextFile>('/files/text', { path, content, version: doc.version, encoding: doc.encoding })
      doc = { ...saved, content }
      changed(parent(path))
      return true
    } catch (e) {
      showError(e, t`Notepad`)
      return false
    } finally {
      saving = false
    }
  }
  async function reload(from = part?.at) {
    if (dirty && !(await confirm(t`Load the file again? What you changed is lost.`, t`Notepad`, t`Reload`, 'warning'))) return
    try {
      doc = await readText(doc.path, from)
      text = doc.content
    } catch (e) {
      showError(e, t`Notepad`)
    }
  }
  let editor = $state<Editor>()
  let info = $state({ line: 1, col: 1, lines: 1, language: '' })
  let wrap = $state(localStorage.getItem('s95-wrap') === '1')
  $effect(() => localStorage.setItem('s95-wrap', wrap ? '1' : ''))
</script>

<div class="toolbar">
  <button class="tool" disabled={saving || !!part || (!dirty && !!doc.path)} onclick={save}>{t`Save`}</button>
  <button class="tool" disabled={!doc.path} onclick={() => reload()}>{t`Reload`}</button>
  <button class="tool" onclick={() => editor?.find()}>{t`Find`}</button>
  <button class={['tool', { on: wrap }]} aria-pressed={wrap} onclick={() => (wrap = !wrap)}>{t`Word wrap`}</button>
  {#if part && parts > 1}
    <button class="tool" disabled={at < 1} onclick={() => reload(part.at - part.step)}>{t`Previous part`}</button>
    <button class="tool" disabled={at >= parts - 1} onclick={() => reload(part.at + part.step)}>{t`Next part`}</button>
  {/if}
  <button class="tool" onclick={() => close(win)}>{t`Exit`}</button>
</div>
<LazyEditor bind:api={editor} bind:value={text} path={doc.path} label={t`Text`} {wrap} readonly={!!part} onsave={() => part || save()} oninfo={(i) => (info = i)} />
<div class="status"><span class="grow">{doc.path || t`New file`}</span>{#if part}<span>{part.raw ? t`Raw data` : t`Read only`}, {bytes(part.size)}{parts > 1 ? `, ${at + 1} / ${parts}` : ''}</span>{:else}<span>{info.language}</span>{/if}{#if doc.encoding}<span>{doc.encoding}</span>{/if}<span>{t`Line ${info.line} of ${info.lines}, column ${info.col}`}</span></div>
