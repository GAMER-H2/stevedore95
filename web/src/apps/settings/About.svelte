<script lang="ts">
  // Settings > About.
  import { bytes } from '../../lib/format'
  import { t } from '../../lib/i18n'
  import { session } from '../../lib/session.svelte'
  import { server, serverInfo } from '../../lib/state.svelte'
  import { roleNames, type ServerInfo } from '../../lib/types'
  import Icon from '../../ui/Icon.svelte'
  let sys = $state<ServerInfo | null>(null)
  serverInfo().then((s) => (sys = s), () => {})
</script>

<div class="row about"><Icon name="logo" size={64} /><div class="selectable"><b>Stevedore95</b><br />{t`Version ${sys?.version}`}<br />{t`Logged on as ${session.user?.name} (${roleNames[session.user?.role ?? 'user']})`}<br /><br />{sys?.system.hostname}<br />{sys?.system.os} ({sys?.system.arch})<br />{t`Kernel ${sys?.system.kernel}`}<br />{t`${sys?.system.cpu || t`Unknown processor`}, ${sys?.system.cores} threads`}<br />{t`${bytes(server.stats?.memTotal ?? 0)} memory`}</div></div>
{#if sys && !sys.root}<p class="note"><Icon name="warning" /> {t`Not running as root, so disk, power and some file features won't work.`}</p>{/if}
<hr /><p class="muted">{t`Interface font from 98.css, based on "MS Sans Serif" by lou (CC BY-SA 3.0); larger sizes are drawn from Liberation fonts (SIL OFL 1.1). App icons from Dashboard Icons. Not affiliated with Microsoft.`}</p><p class="muted">{t`Japanese, Chinese and Korean letters are from Fusion Pixel Font and GNU Unifont, and the symbols of the Wingdings language are drawn from Noto Sans Symbols (all SIL OFL 1.1).`}</p><p class="muted">{t`The themes use DejaVu Sans, and Selawik by Microsoft (SIL OFL 1.1), where Tahoma and Segoe UI aren't installed. All their icons were drawn for Stevedore95.`}</p>

<style>
  .about { gap: 20px; align-items: flex-start; margin-bottom: 12px; line-height: 1.5; }
</style>
