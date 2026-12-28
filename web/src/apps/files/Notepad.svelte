<script lang="ts">
  import { t } from '../../lib/i18n'
  import { get, put, q } from '../../lib/api'
  import { choose, prompt, showError } from '../../lib/dialogs.svelte'
  import { changed } from '../../lib/files.svelte'
  import { basename, parent } from '../../lib/format'
  import { close, type Win } from '../../lib/windows/wm.svelte'
  import type EditorView from '../../ui/Editor.svelte'
  import LazyEditor from '../../ui/LazyEditor.svelte'
  type Editor = ReturnType<typeof EditorView>
  interface Text { path: string; content: string; version: string }
  /** dir is set for a new file that has no path yet. */
  let { win, file, dir = '/', draft }: { win: Win; file?: Text; dir?: string; draft?: string } = $props()
  // svelte-ignore state_referenced_locally
  let doc = $state<Text>(file ?? { path: '', content: '', version: '' })
  // svelte-ignore state_referenced_locally
  let text = $state(draft ?? doc.content)
  let saving = $state(false)
  const dirty = $derived(text !== doc.content)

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
      const saved = await put<Text>('/files/text', { path, content, version: doc.version })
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
  async function reload() {
    try {
      doc = await get<Text>('/files/text?path=' + q(doc.path))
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
  <button class="tool" disabled={saving || (!dirty && !!doc.path)} onclick={save}>{t`Save`}</button>
  <button class="tool" disabled={!doc.path} onclick={reload}>{t`Reload`}</button>
  <button class="tool" onclick={() => editor?.find()}>{t`Find`}</button>
  <button class={['tool', { on: wrap }]} aria-pressed={wrap} onclick={() => (wrap = !wrap)}>{t`Word wrap`}</button>
  <button class="tool" onclick={() => close(win)}>{t`Exit`}</button>
</div>
<LazyEditor bind:api={editor} bind:value={text} path={doc.path} label={t`Text`} {wrap} onsave={save} oninfo={(i) => (info = i)} />
<div class="status"><span class="grow">{doc.path || t`New file`}</span><span>{info.language}</span><span>{t`Line ${info.line} of ${info.lines}, column ${info.col}`}</span></div>
