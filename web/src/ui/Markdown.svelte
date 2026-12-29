<script lang="ts">
  import { markdown, type Block, type Inline } from '../lib/markdown'
  import type { Snippet } from 'svelte'
  let { text, words: own, file }: { text: string; /** Draws plain text. */ words?: Snippet<[string]>; /** Opens a file of the server. */ file?: (path: string) => unknown } = $props()
  const blocks = $derived(markdown(text))
</script>

{#snippet words(list: Inline[])}{#each list as x, i (i)}{#if typeof x === 'string'}{#if own}{@render own(x)}{:else}{x}{/if}{:else if x.kind === 'code'}<code>{x.text}</code>{:else if x.kind === 'file'}{#if file}<button class="link" title={x.path} onclick={() => file(x.path)}>{@render words(x.in)}</button>{:else}<code>{@render words(x.in)}</code>{/if}{:else if x.kind === 'a'}<a href={x.to} target="_blank" rel="noreferrer">{@render words(x.in)}</a>{:else}<svelte:element this={x.kind}>{@render words(x.in)}</svelte:element>{/if}{/each}{/snippet}
{#snippet draw(list: Block[])}
  {#each list as b, i (i)}
    {#if b.kind === 'p'}<p>{@render words(b.in)}</p>
    {:else if b.kind === 'h'}<p><b>{@render words(b.in)}</b></p>
    {:else if b.kind === 'code'}<pre>{b.text}</pre>
    {:else if b.kind === 'hr'}<hr />
    {:else if b.kind === 'quote'}<blockquote>{@render draw(b.in)}</blockquote>
    {:else if b.kind === 'list'}<svelte:element this={b.ordered ? 'ol' : 'ul'} start={b.ordered ? b.start : undefined}>{#each b.items as item, n (n)}<li>{@render draw(item)}</li>{/each}</svelte:element>
    {:else if b.kind === 'table'}<div class="wide"><table><thead><tr>{#each b.head as c, n (n)}<th>{@render words(c)}</th>{/each}</tr></thead><tbody>{#each b.rows as r, n (n)}<tr>{#each r as c, m (m)}<td>{@render words(c)}</td>{/each}</tr>{/each}</tbody></table></div>{/if}
  {/each}
{/snippet}

<div class="md selectable readable">{@render draw(blocks)}</div>

<style>
  .md { overflow-wrap: anywhere; min-width: 0; }
  p { margin: 0 0 6px; white-space: pre-wrap; } .md > :global(:last-child), li > :global(:last-child) { margin-bottom: 0; }
  pre { margin: 0 0 6px; padding: 5px 6px; background: var(--face); color: var(--text); box-shadow: var(--thin); overflow: auto; }
  pre, code { font: var(--mono-font-size)/var(--mono-line) var(--mono), monospace; } code { background: var(--face); color: var(--text); padding: 0 2px; }
  ul, ol { margin: 0 0 6px; padding-left: 22px; } li > :global(p) { margin-bottom: 2px; }
  blockquote { margin: 0 0 6px; padding-left: 8px; box-shadow: inset 2px 0 var(--shadow); }
  .link, .link:not(:disabled):active { display: inline; min-width: 0; min-height: 0; padding: 0; background: none; box-shadow: none; color: var(--link); text-decoration: underline; text-align: left; font: inherit; white-space: normal; overflow-wrap: anywhere; }
  .wide { overflow: auto; margin-bottom: 6px; } table { border-collapse: collapse; }
  th, td { padding: 2px 8px; text-align: left; vertical-align: top; box-shadow: inset 0 0 0 1px var(--shadow); } th { background: var(--face); color: var(--text); font-weight: 400; }
</style>
