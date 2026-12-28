<script lang="ts">
  // The lettering of the logo. "95" can have a colour of its own.
  import { LETTERS, ninetyFive, stevedore } from './logo'
</script>

<svg class="wordmark" viewBox="0 0 {LETTERS.width} {LETTERS.height}" role="img" aria-label="Stevedore95"><path d={stevedore} /><path class="n95" d={ninetyFive} /></svg>

<style>
  svg { display: block; fill: currentColor; }
</style>
