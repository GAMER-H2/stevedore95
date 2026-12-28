<script lang="ts">
  // Settings > Appearance.
  import { t } from '../../lib/i18n'
  import type { Settings } from '../../lib/types'
  import Background from './Background.svelte'
  import ScreenPreview from './ScreenPreview.svelte'
  import ScreenSaver from './ScreenSaver.svelte'
  import Themes from './Themes.svelte'
  import Wallpapers from './Wallpapers.svelte'
  let { form = $bindable(), id }: { form: Settings; id: number } = $props()
</script>

<fieldset data-section="theme"><legend>{t`Theme`}</legend><Themes {form} /></fieldset>
<div class="split">
  <div class="grow">
    <div data-section="wallpaper"><Wallpapers bind:form {id} /></div>
    <Background bind:form {id} />
    <div data-section="saver"><ScreenSaver bind:form {id} /></div>
  </div>
  <div class="screen"><ScreenPreview look={form} /></div>
</div>

<style>
  .split { display: flex; gap: 14px; align-items: flex-start; } .split > .grow { min-width: 0; }
  .screen { position: sticky; top: 0; padding-top: 8px; }
  :global(.w480) .split { flex-direction: column-reverse; align-items: stretch; } :global(.w480) .screen { position: static; }
</style>
