<script lang="ts">
  // A list of images on Docker Hub, on the pages of the app store.
  import type { Snippet } from 'svelte'
  import { get } from '../../lib/api'
  import { count } from '../../lib/format'
  import { t } from '../../lib/i18n'
  import type { HubImage } from '../../lib/types'
  import AppIcon from '../../ui/AppIcon.svelte'
  let { from, link }: { /** An address of the API that takes a page. */ from: string; link: Snippet<[to: string, text: string]> } = $props()
  let images = $state<HubImage[]>([])
  let page = $state(0)
  let more = $state(true)
  let busy = $state(false)
  let error = $state('')
  async function load() {
    busy = true
    error = ''
    try {
      const next = await get<{ images: HubImage[]; more: boolean }>(`${from}&page=${page + 1}`)
      images.push(...next.images.filter((x) => !images.some((y) => y.name === x.name)))
      more = next.more
      page++
    } catch (e) {
      error = (e as Error).message
    }
    busy = false
  }
  load()
</script>

<table class="results"><tbody>
  {#each images as x (x.name)}
    <tr><td class="ico"><AppIcon src={x.name.split('/').at(-1)} /></td><td><b>{@render link('hub/' + x.name, x.name)}</b>{#if x.official} <span class="got">{t`OFFICIAL`}</span>{/if}<br />{x.description}<br /><small>{t`${count(x.pulls)} downloads`}</small></td></tr>
  {/each}
</tbody></table>
{#if error}<p>{error} <button onclick={load}>{t`Try again`}</button></p>
{:else if busy}<p>{t`Loading...`}</p>
{:else if more}<p><button onclick={load}>{t`Show more`}</button></p>
{:else if !images.length}<p>{t`Nothing found.`}</p>{/if}

<style>
  td { overflow-wrap: anywhere; }
</style>
