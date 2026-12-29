<script lang="ts">
  import { d } from '../../lib/look/scale.svelte'
  import { emojis } from '../../lib/messages.svelte'
  let { name, big }: { name: string; big?: boolean } = $props()
  let wide = $state(0), high = $state(0)
  const by = $derived(big ? 2 : 1)
</script>

<img src={emojis.get(name)} alt=":{name}:" title=":{name}:" draggable="false" bind:naturalWidth={wide} bind:naturalHeight={high} width={wide ? d(wide * by) : undefined} height={high ? d(high * by) : undefined} />

<style>
  img { vertical-align: middle; image-rendering: pixelated; margin: 0 1px; }
</style>
