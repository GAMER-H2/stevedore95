<script lang="ts">
  // Another tab of this browser shows the same desktop now.
  import { t } from '../lib/i18n'
  import Icon from '../ui/Icon.svelte'
</script>

<div class="wall"><div class="box" role="alertdialog" aria-label="Stevedore95">
  <div class="title">Stevedore95</div>
  <div class="row main"><Icon name="info" size={32} /><div><p>{t`This session is open in another tab.`}</p><p class="muted">{t`Your windows are there. They come back here if you go on in this tab.`}</p></div></div>
  <div class="row end"><!-- svelte-ignore a11y_autofocus --><button class="default" autofocus onclick={() => location.reload()}>{t`Use this tab`}</button></div>
</div></div>

<style>
  .wall { position: fixed; inset: 0; display: grid; place-items: center; background: #008080; }
  .box { width: min(360px, 96%); padding: 3px; background: var(--face); box-shadow: var(--window); }
  .title { padding: 2px 4px; background: var(--title); color: var(--title-text); font-weight: 700; }
  .main { gap: 14px; padding: 16px 12px 6px; align-items: flex-start; } .end { padding: 6px 12px 12px; }
</style>
