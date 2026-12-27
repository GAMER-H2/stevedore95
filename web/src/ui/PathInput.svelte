<script lang="ts">
  // A folder on the server: type it, or browse for it.
  import { t } from '../lib/i18n'
  import { browse } from '../lib/storage'
  let { value = $bindable(), id, label, placeholder = '/mnt/...', disabled = false }: { value: string; id?: string; label?: string; placeholder?: string; disabled?: boolean } = $props()
</script>

<span class="row"><input {id} class="grow" type="text" bind:value {placeholder} {disabled} aria-label={label} spellcheck="false" />
  <button type="button" {disabled} onclick={() => browse((p) => (value = p), value || '/mnt')}>{t`Browse...`}</button></span>

<style>button { min-width: 0; }</style>
