<script lang="ts">
  let { lines }: { lines: string[] } = $props()
  const kind = (l: string) => (l[0] === '+' ? 'plus' : l[0] === '-' ? 'minus' : l.startsWith('@@') ? 'at' : '')
</script>

<div class="diff selectable"><div>{#each lines as l, i (i)}<div class={kind(l)}>{l || ' '}</div>{/each}</div></div>

<style>
  /* Its own colours, as they mean something. */
  .diff { overflow: auto; background: #fff; color: #000; font: var(--mono-font-size)/var(--mono-line) var(--mono), monospace; white-space: pre; box-shadow: var(--thin); padding: 2px; }
  .diff > div { width: max-content; min-width: 100%; } .diff > div > div { padding: 0 4px; }
  .plus { background: #d8ffd8; } .minus { background: #ffdcdc; } .at { color: #000080; background: #e4e4f4; }
</style>
