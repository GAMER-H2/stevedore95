<script lang="ts">
  // A text editor with syntax colours. Loaded with import(), as CodeMirror is large.
  import { t as say } from '../lib/i18n'
  import { defaultKeymap, history, historyKeymap, indentWithTab } from '@codemirror/commands'
  import { HighlightStyle, LanguageDescription, bracketMatching, foldGutter, foldKeymap, indentOnInput, indentUnit, syntaxHighlighting } from '@codemirror/language'
  import { languages } from '@codemirror/language-data'
  import { highlightSelectionMatches, openSearchPanel, search, searchKeymap } from '@codemirror/search'
  import { Compartment, EditorState } from '@codemirror/state'
  import { EditorView, drawSelection, highlightActiveLine, highlightActiveLineGutter, highlightSpecialChars, keymap, lineNumbers, rectangularSelection } from '@codemirror/view'
  import { tags as t } from '@lezer/highlight'
  import { untrack } from 'svelte'
  import { indentOf, lineBreakOf, special } from '../lib/i18n/languages'
  import type { SharedText } from '../lib/texts.svelte'
  import { Sync } from './shared'

  let { value = $bindable(), shared, at, path, label, wrap = false, readonly = false, onsave, oninfo }: {
    value?: string; /** A text that others may have open as well, instead of value. */ shared?: SharedText; /** Where the cursor was, and how far it was scrolled. */ at?: number[]; path: string; label: string; wrap?: boolean; readonly?: boolean
    onsave?: () => void
    oninfo?: (i: { line: number; col: number; lines: number; language: string }) => void
  } = $props()

  // The colours of 90s Visual C++ and Visual Basic.
  const colours = HighlightStyle.define([
    { tag: [t.keyword, t.operatorKeyword, t.modifier, t.definitionKeyword, t.controlKeyword, t.moduleKeyword, t.self, t.null, t.bool, t.atom], color: '#0000ff' },
    { tag: [t.comment, t.meta], color: '#008000' },
    { tag: [t.string, t.special(t.string), t.character, t.regexp, t.escape], color: '#a31515' },
    { tag: [t.number, t.unit, t.color], color: '#800080' },
    { tag: [t.propertyName, t.definition(t.propertyName), t.attributeName, t.labelName], color: '#000080' },
    { tag: [t.typeName, t.className, t.namespace, t.standard(t.name)], color: '#008080' },
    { tag: [t.tagName, t.angleBracket], color: '#800000' },
    { tag: [t.attributeValue], color: '#0000ff' },
    { tag: t.heading, color: '#000080', fontWeight: '700' }, { tag: t.strong, fontWeight: '700' }, { tag: t.emphasis, fontStyle: 'italic' },
    { tag: [t.link, t.url], color: '#0000ff', textDecoration: 'underline' }, { tag: [t.quote, t.monospace], color: '#800000' },
    { tag: t.inserted, color: '#008000' }, { tag: t.deleted, color: '#c00000' }, { tag: t.invalid, color: '#ff0000' },
  ])

  let host = $state<HTMLElement>()
  let view = $state.raw<EditorView>()
  /** What the editor last gave out, to tell the user's edits from a new text. */
  let own = ''
  let language = $state('')
  const lang = new Compartment(), wrapping = new Compartment(), locked = new Compartment()
  const lock = (on: boolean) => [EditorState.readOnly.of(on), EditorView.editable.of(!on)]

  const fresh = (text: string, sync?: Sync) => EditorState.create({
    doc: sync?.doc ?? text,
    extensions: [
      sync?.extension ?? [], EditorState.lineSeparator.of(sync ? (shared!.start!.windows ? '\r\n' : '\n') : lineBreakOf(text)), indentUnit.of(indentOf(text)), EditorState.tabSize.of(4),
      EditorState.phrases.of({ next: say`Next`, previous: say`Previous`, all: say`Select all`, 'match case': say`Match case`, regexp: say`Pattern`, 'by word': say`Whole words`, replace: say`Replace`, 'replace all': say`Replace all`, 'Go to line': say`Go to line` }),
      lineNumbers(), foldGutter({ openText: '-', closedText: '+' }), highlightSpecialChars(), history(), drawSelection(), rectangularSelection(), indentOnInput(), bracketMatching(),
      highlightActiveLine(), highlightActiveLineGutter(), highlightSelectionMatches(), search({ top: true }), syntaxHighlighting(colours),
      keymap.of([{ key: 'Mod-s', run: () => (onsave?.(), true) }, indentWithTab, ...searchKeymap, ...historyKeymap, ...foldKeymap, ...defaultKeymap]),
      EditorView.contentAttributes.of({ 'aria-label': label, spellcheck: 'false' }),
      EditorView.updateListener.of((u) => {
        if (u.docChanged && !shared) value = own = u.state.sliceDoc()
        if (u.docChanged || u.selectionSet) info(u.state)
      }),
      lang.of([]), wrapping.of(wrap ? EditorView.lineWrapping : []), locked.of(lock(readonly)),
    ],
  })
  function info(s: EditorState) {
    const at = s.selection.main.head, line = s.doc.lineAt(at)
    oninfo?.({ line: line.number, col: at - line.from + 1, lines: s.doc.lines, language })
  }

  $effect(() => {
    const parent = host
    if (!parent) return
    // Made once: typing changes value, and must not build a new editor.
    const s = shared, from = s?.start // another one if it has to begin again
    if (s && !from) return
    let stop = () => {}
    const v = untrack(() => {
      if (!s) return new EditorView({ parent, state: fresh((own = value ?? '')) })
      const sync = new Sync(s), v = new EditorView({ parent, state: fresh(sync.doc.sliceString(0, 20_000), sync) })
      stop = sync.attach(v)
      if (at) {
        const n = v.state.doc.length
        v.dispatch({ selection: { anchor: Math.min(at[0]!, n), head: Math.min(at[1]!, n) } })
        v.requestMeasure({ read: () => {}, write: () => (v.scrollDOM.scrollTop = at![2]!) })
      }
      return v
    })
    view = v
    return () => (stop(), v.destroy())
  })
  $effect(() => {
    const v = view
    if (!v || shared || value === own) return
    own = value ?? ''
    untrack(() => {
      const top = v.scrollDOM.scrollTop
      v.setState(fresh(own)) // reloaded from the server
      v.requestMeasure({ read: () => {}, write: () => (v.scrollDOM.scrollTop = top) })
      colour(v)
    })
  })
  $effect(() => view?.dispatch({ effects: wrapping.reconfigure(wrap ? EditorView.lineWrapping : []) }))
  $effect(() => view?.dispatch({ effects: locked.reconfigure(lock(readonly)) }))

  async function colour(v: EditorView) {
    const p = path, name = special(p, v.state.sliceDoc(0, 5000))
    const file = p.split('/').pop()!
    const found = name ? LanguageDescription.matchLanguageName(languages, name) : LanguageDescription.matchFilename(languages, file) ?? LanguageDescription.matchFilename(languages, file.toLowerCase())
    language = found?.name ?? say`Plain text`
    info(v.state)
    // Without its language, the text is still there, only without colours.
    const support = await found?.load().catch(() => undefined)
    if (view === v && p === path) v.dispatch({ effects: lang.reconfigure(support ?? []) })
  }
  $effect(() => {
    void path
    const v = view
    if (v) untrack(() => colour(v))
  })

  export const find = () => view && openSearchPanel(view)
  export const focus = () => view?.focus()
  export const where = () => view && [view.state.selection.main.anchor, view.state.selection.main.head, Math.round(view.scrollDOM.scrollTop)]
</script>

<div class="editor sunken" bind:this={host}></div>

<style>
  @keyframes -global-who { 0%, 80% { opacity: 1; } }
  .editor { flex: 1; min-width: 0; min-height: 0; padding: 2px; display: flex; }
  .editor :global {
    .cm-editor { flex: 1; min-width: 0; outline: 0; background: var(--field); color: var(--field-text); }
    .cm-scroller { font: var(--mono-font-size)/15px var(--mono), monospace; overflow: auto; }
    .cm-content { user-select: text; -webkit-user-select: text; }
    .cm-content .cm-line { font: inherit; }
    .cm-gutters { background: var(--face); color: var(--muted); border-right: 1px solid var(--shadow); }
    .cm-activeLineGutter { background: #d4d4d4; color: #000; }
    .cm-activeLine { background: #0000000a; }
    .cm-foldGutter .cm-gutterElement { cursor: default; padding: 0 3px; }
    .cm-foldPlaceholder { background: var(--face); border: 1px solid var(--shadow); border-radius: 0; color: #000; }
    .cm-selectionBackground, .cm-editor.cm-focused .cm-selectionBackground { background: #a6caf0 !important; }
    .cm-other { position: relative; margin: 0 -1px; border-left: 2px solid var(--who); }
    .cm-who { position: absolute; left: -2px; bottom: 100%; z-index: 5; padding: 0 3px; background: var(--who); color: #fff; font: 11px/13px var(--ui), Arial, sans-serif; white-space: nowrap; pointer-events: none; opacity: 0; animation: who 2.5s; }
    .cm-line:first-child .cm-who { bottom: auto; top: 100%; }
    .cm-other:hover .cm-who { opacity: 1; }
    .cm-chosen { background: color-mix(in srgb, var(--who) 25%, transparent); }
    .cm-selectionMatch { background: #ffff9980; }
    .cm-matchingBracket, .cm-editor.cm-focused .cm-matchingBracket { background: #c0c0c0; }
    .cm-panels { background: var(--face); color: var(--text); } .cm-panels-top { border-bottom: 1px solid var(--shadow); }
    .cm-gutters { font: var(--mono-font-size)/15px var(--mono), monospace; }
    .cm-search { padding: 5px 22px 5px 6px; display: flex; flex-wrap: wrap; gap: 4px; align-items: center; font: inherit; }
    .cm-search br { display: none; }
    .cm-search label { font-size: 11px; display: inline-flex; align-items: center; gap: 4px; margin: 0 4px 0 2px; }
    .cm-search .cm-textfield { font: var(--font-size)/var(--line) var(--ui), Arial, sans-serif; border: 0; border-radius: 0; background: var(--field); margin: 0; width: 170px; }
    .cm-search .cm-button { font: var(--font-size)/var(--line) var(--ui), Arial, sans-serif; background: var(--face); border: 0; border-radius: 0; margin: 0; min-width: 0; padding: 3px 9px; }
    .cm-search .cm-button:active { background: var(--face); }
    .cm-search button[name='close'] { min-width: 0; min-height: 0; width: 16px; height: 14px; padding: 0; top: 6px; right: 5px; font-size: 11px; line-height: 10px; background: var(--face); box-shadow: var(--raised); }
    .cm-searchMatch { background: #ffff00; } .cm-searchMatch-selected { background: #ff9632; }
  }
</style>
