<script lang="ts">
  import { get, q, toBlobUrl } from '../lib/api'
  import type { Win } from '../lib/wm.svelte'
  let { path, type }: { win: Win; path: string; type: string } = $props()
  let url = $state('')
  let error = $state('')
  $effect(() => {
    let made = ''
    get<{ data: string }>('/files/image?path=' + q(path)).then((r) => (url = made = toBlobUrl(r.data, type)), (e) => (error = e.message))
    return () => URL.revokeObjectURL(made)
  })
</script>

<div class="sunken view">
  {#if error}<p>{error}</p>{:else if url}<img src={url} alt={path} onerror={() => (error = "This picture can't be shown.")} />{:else}<p>Loading...</p>{/if}
</div>

<style>
  .view { flex: 1; min-height: 0; display: grid; place-items: center; padding: 4px; background: #808080; }
  img { max-width: 100%; max-height: 100%; object-fit: contain; min-height: 0; }
</style>
