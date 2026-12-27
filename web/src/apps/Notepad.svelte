<script lang="ts">
  import { get, put, q } from '../lib/api'
  import { choose, prompt, showError } from '../lib/dialogs.svelte'
  import { basename } from '../lib/format'
  import { close, type Win } from '../lib/wm.svelte'
  import type EditorView from '../ui/Editor.svelte'
  import LazyEditor from '../ui/LazyEditor.svelte'
  type Editor = ReturnType<typeof EditorView>
  interface Text { path: string; content: string; version: string }
  /** dir is set for a new file that has no path yet. */
  let { win, file, dir = '/' }: { win: Win; file?: Text; dir?: string } = $props()
  // svelte-ignore state_referenced_locally
  let doc = $state<Text>(file ?? { path: '', content: '', version: '' })
  // svelte-ignore state_referenced_locally
  let text = $state(doc.content)
  let saving = $state(false)
  const dirty = $derived(text !== doc.content)

  $effect(() => {
    win.title = `${dirty ? '*' : ''}${doc.path ? basename(doc.path) : 'Untitled'} - Notepad`
    win.beforeClose = async () => {
      if (!dirty) return true
      const b = await choose(`The text in ${doc.path || 'Untitled'} has changed.\n\nDo you want to save the changes?`, 'Notepad', ['Yes', 'No', 'Cancel'], 'warning')
      return b === 'No' || (b === 'Yes' && (await save()))
    }
  })

  async function save(): Promise<boolean> {
    let path = doc.path
    if (!path) {
      const p = await prompt('Save as (full path):', 'Save As', dir === '/' ? '/' : dir + '/')
      if (!p) return false
      path = p
    }
    saving = true
    try {
      const content = text
      const saved = await put<Text>('/files/text', { path, content, version: doc.version })
      doc = { ...saved, content }
      return true
    } catch (e) {
      showError(e, 'Notepad')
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
      showError(e, 'Notepad')
    }
  }
  let editor = $state<Editor>()
  let info = $state({ line: 1, col: 1, lines: 1, language: '' })
  let wrap = $state(localStorage.getItem('s95-wrap') === '1')
  $effect(() => localStorage.setItem('s95-wrap', wrap ? '1' : ''))
</script>

<div class="toolbar">
  <button class="tool" disabled={saving || (!dirty && !!doc.path)} onclick={save}>Save</button>
  <button class="tool" disabled={!doc.path} onclick={reload}>Reload</button>
  <button class="tool" onclick={() => editor?.find()}>Find</button>
  <button class={['tool', { on: wrap }]} aria-pressed={wrap} onclick={() => (wrap = !wrap)}>Word wrap</button>
  <button class="tool" onclick={() => close(win)}>Exit</button>
</div>
<LazyEditor bind:api={editor} bind:value={text} path={doc.path} label="Text" {wrap} onsave={save} oninfo={(i) => (info = i)} />
<div class="status"><span class="grow">{doc.path || 'New file'}</span><span>{info.language}</span><span>Line {info.line} of {info.lines}, column {info.col}</span></div>
