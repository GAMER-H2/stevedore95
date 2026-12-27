<script lang="ts">
  import { t } from '../lib/i18n'
  import type { ComponentProps } from 'svelte'
  import type Editor from './Editor.svelte'
  let { value = $bindable(), api = $bindable(), ...rest }: ComponentProps<typeof Editor> & { api?: ReturnType<typeof Editor> } = $props()
</script>

{#await import('./Editor.svelte')}<div class="sunken wait">{t`Loading...`}</div>
{:then m}<m.default bind:this={api} bind:value {...rest} />
{:catch}<textarea class="grow" bind:value aria-label={rest.label} spellcheck="false" wrap="off" readonly={rest.readonly}></textarea>{/await}

<style>
  .wait { flex: 1; padding: 6px; }
</style>
