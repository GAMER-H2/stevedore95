<script lang="ts">
  // The colour and pattern in Settings > Appearance.
  import { t } from '../../lib/i18n'
  import type { Settings } from '../../lib/types'
  let { form = $bindable(), id }: { form: Settings; id: number } = $props()
  const colours = ['#008080', '#000080', '#3a6ea5', '#004000', '#400040', '#808080', '#000000', '#a05010']
  const patterns = [['none', t`(None)`], ['dots', t`Dots`], ['tiles', t`Tiles`], ['bricks', t`Bricks`]]
</script>

<fieldset><legend>{t`Background`}</legend>
  <div class="row wrap">{#each colours as c (c)}<button class={['swatch', { on: form.background === c }]} style:background={c} aria-label={t`Colour ${c}`} onclick={() => (form.background = c)}></button>{/each}
    <label class="row">{t`Other:`} <input type="color" bind:value={form.background} /></label></div>
  <div class="form" style="margin-top: 8px"><label for="p{id}">{t`Pattern:`}</label><select id="p{id}" bind:value={form.pattern}>{#each patterns as [v, n] (v)}<option value={v}>{n}</option>{/each}</select></div></fieldset>

<style>
  .swatch, .swatch:not(:disabled):active { min-width: 0; width: 24px; height: 22px; padding: 0; box-shadow: var(--sunken); }
  .swatch.on { outline: 2px solid #000; outline-offset: 1px; }
  input[type='color'] { width: 40px; height: 22px; padding: 2px; border: 0; background: #fff; box-shadow: var(--sunken); }
</style>
