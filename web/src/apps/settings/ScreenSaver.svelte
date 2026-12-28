<script lang="ts">
  // The screen saver in Settings > Appearance.
  import { t } from '../../lib/i18n'
  import { saverNames } from '../../lib/look/savers'
  import type { Settings } from '../../lib/types'
  let { form = $bindable(), id }: { form: Settings; id: number } = $props()
</script>

<fieldset><legend>{t`Screen saver`}</legend>
  <select aria-label={t`Screen saver`} bind:value={form.saver}>{#each saverNames as [v, n] (v)}<option value={v}>{n}</option>{/each}</select>
  <p class="muted">{t`Plays over the background, behind your icons and windows.`}</p>
  {#if form.saver !== 'none'}
    <label class="check"><input type="radio" name="s{id}" value="always" bind:group={form.saverWhen} />{t`Always`}</label>
    <div class="row" style="margin-top: 8px"><label class="check"><input type="radio" name="s{id}" value="idle" bind:group={form.saverWhen} />{t`After`}</label>
      <input type="number" aria-label={t`Minutes`} min="1" max="999" style="width: 52px" disabled={form.saverWhen !== 'idle'} bind:value={form.saverMinutes} />{t`minutes without mouse or keyboard`}</div>
  {/if}
</fieldset>
<p class="muted">{t`To save power, effects and video wallpapers pause while windows cover the whole desktop or this browser tab is hidden.`}</p>

<style>
  fieldset p { margin: 8px 0; } fieldset p:last-child { margin-bottom: 0; }
</style>
