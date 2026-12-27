<script lang="ts" module>
  /** Where the content goes in a text: t`Type ${SLOT} to confirm:` */
  export const SLOT = '\u0001', SLOT2 = '\u0002'
</script>

<script lang="ts">
  // A translated sentence with something inside, such as a link. Where that goes depends on the language.
  import type { Snippet } from 'svelte'
  let { text, children, second }: { text: string; children: Snippet; second?: Snippet } = $props()
</script>

{#each text.split(/(\x01|\x02)/) as part, i (i)}{#if part === SLOT}{@render children()}{:else if part === SLOT2}{@render second?.()}{:else}{part}{/if}{/each}
