<script lang="ts">
  // The lettering of the logo. "95" can have a colour of its own.
  import { theme } from '../lib/look/theme.svelte'
  import { LETTERS, ninetyFive, stevedore } from './logo'
</script>

{#if theme.title}<img class="wordmark" src={theme.title} alt="Stevedore95" draggable="false" />{:else}<svg class="wordmark" viewBox="0 0 {LETTERS.width} {LETTERS.height}" role="img" aria-label="Stevedore95"><path d={stevedore} /><path class="n95" d={ninetyFive} /></svg>{/if}

<style>
  img { display: block; object-fit: contain; object-position: 0 100%; }
  svg { display: block; fill: currentColor; }
</style>
