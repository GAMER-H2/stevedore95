<script lang="ts">
  import { appIcon } from '../lib/api'
  import { d } from '../lib/look/scale.svelte'
  import Icon from './Icon.svelte'
  let { src, size = 32 }: { src?: string; size?: number } = $props()
  let url = $state<string | null>(null)
  $effect(() => {
    let live = true
    url = null
    if (src) appIcon(src).then((u) => live && (url = u))
    return () => (live = false)
  })
</script>

{#if url}
  <img src={url} width={d(size)} height={d(size)} alt="" draggable="false" />
{:else}
  <Icon name="crate" {size} />
{/if}

<style>
  img { object-fit: contain; flex: none; vertical-align: middle; }
</style>
