<script lang="ts">
  // Settings > Server.
  import { t } from '../../lib/i18n'
  import type { Settings } from '../../lib/types'
  import Tailscale from './Tailscale.svelte'
  let { form = $bindable(), id }: { form: Settings; id: number } = $props()
</script>

<fieldset><legend>{t`Server`}</legend><div class="form">
  <label for="n{id}">{t`Name:`}</label><input id="n{id}" type="text" bind:value={form.serverName} />
  <label for="u{id}">{t`Terminal account:`}</label><input id="u{id}" type="text" bind:value={form.terminalUser} placeholder="root" />
  <span class="help">{t`The account the Terminal logs in as. Store apps also run as this account where they can.`}</span></div></fieldset>
<fieldset data-section="bin"><legend>{t`Recycle Bin`}</legend>
  <div class="form"><label for="r{id}">{t`Delete permanently after:`}</label><select id="r{id}" bind:value={form.recycleDays}>{#each [7, 14, 30, 90] as n (n)}<option value={n}>{t`#recycle ${n} days`}</option>{/each}<option value={-1}>{t`#recycle Never`}</option></select></div></fieldset>
<fieldset data-section="tailscale"><legend>{t`Remote access`}</legend><Tailscale /></fieldset>
