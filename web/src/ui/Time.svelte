<script lang="ts">
  // A clock that keeps its width while it counts.
  let { text }: { text: string } = $props()
</script>

{#each text as c, i (i)}{#if c >= '0' && c <= '9'}<span class="fixed digit" data-room="0">{c}</span>{:else}{c}{/if}{/each}
