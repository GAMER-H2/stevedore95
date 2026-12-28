<script lang="ts">
  // The Keyboard tab in Settings.
  import { t } from '../../lib/i18n'
  import { combo, groups, keyOf, pretty, recording, usable, visible, type Action, type Keys } from '../../lib/windows/shortcuts.svelte'
  let { keys = $bindable() }: { keys: Keys } = $props()
  let waiting = $state('')
  let note = $state('')
  const all = groups.flatMap((g) => g.actions)

  function listen(id: string) {
    waiting = id
    recording.on = !!id
  }
  $effect(() => () => void (recording.on = false))

  function set(a: Action, c: string) {
    const next = { ...keys }
    note = ''
    const other = c && all.find((x) => x.id !== a.id && keyOf(x, next) === c)
    if (other) {
      next[other.id] = ''
      note = t`${pretty(c)} was used for "${other.label}", which now has no keys.`
    }
    if (c === a.key) delete next[a.id]
    else next[a.id] = c
    keys = next
  }
  function key(e: KeyboardEvent, a: Action) {
    if (waiting !== a.id) return
    e.preventDefault()
    e.stopPropagation()
    if (e.key === 'Escape') return listen('')
    if ((e.key === 'Backspace' || e.key === 'Delete') && !e.ctrlKey && !e.altKey && !e.metaKey) return (set(a, ''), listen(''))
    const c = combo(e)
    if (!c) return
    if (!usable(c)) return void (note = t`Use Ctrl, Alt or a function key, so that normal typing still works.`)
    set(a, c)
    listen('')
  }
</script>

<div class="sunken scroll">
  <table class="list"><tbody>
    {#each groups as g (g.title)}
      <tr><th colspan="2">{g.title}</th></tr>
      {#each g.actions.filter(visible) as a (a.id)}
        <tr><td>{a.label}</td><td class="right"><button class={['key', { on: waiting === a.id }]} onclick={() => listen(waiting === a.id ? '' : a.id)} onkeydown={(e) => key(e, a)} onblur={() => waiting === a.id && listen('')}>{waiting === a.id ? t`Press keys...` : pretty(keyOf(a, keys))}</button></td></tr>
      {/each}
    {/each}
  </tbody></table>
</div>
<p class="muted" style="margin: 8px 0">{note || t`Click a shortcut, then press the new keys. Backspace removes it, Escape cancels. Some keys, such as Ctrl+W, always belong to your browser.`}</p>
<div><button disabled={!Object.keys(keys).length} onclick={() => ((keys = {}), (note = ''))}>{t`Restore defaults`}</button></div>

<style>
  .scroll { flex: 1; min-height: 120px; overflow: auto; padding: 2px; }
  .right { text-align: right; } .key { min-width: 130px; min-height: 19px; padding: 1px 8px; }
  th { font-weight: 700 !important; }
</style>
