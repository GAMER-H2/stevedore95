<script lang="ts">
  // The Docker part of Settings > Apps.
  import { post } from '../../lib/api'
  import { confirm, showError } from '../../lib/dialogs.svelte'
  import { t, tr } from '../../lib/i18n'
  import { follow } from '../../lib/jobs.svelte'
  import { serverInfo } from '../../lib/state.svelte'
  import type { JobView } from '../../lib/types'
  import Icon from '../../ui/Icon.svelte'
  async function prune() {
    if (!(await confirm(t`Delete old image versions left behind by updates?\n\nImages that still have a name are kept, even if no container uses them. Your app data is not touched.`, t`Clean Up`, t`Clean up`))) return
    await post<JobView>('/prune').then(follow, showError)
  }
</script>

{#await serverInfo()}<p>{t`Loading...`}</p>
{:then sys}
{#if sys.docker}
  <fieldset><legend>{t`Docker Engine`}</legend><div class="form selectable">
    <span>{t`Version:`}</span><span>{sys.docker.ServerVersion}</span><span>{t`Containers:`}</span><span>{t`${sys.docker.ContainersRunning} running, ${sys.docker.Containers} in total`}</span>
    <span>{t`Images:`}</span><span>{sys.docker.Images}</span><span>{t`Data folder:`}</span><span>{sys.docker.DockerRootDir} ({sys.docker.Driver})</span></div></fieldset>
  <fieldset><legend>{t`Clean up`}</legend><div class="row"><span class="grow">{t`Old images are left behind after updates.`}</span><button onclick={prune}>{t`Delete old versions...`}</button></div></fieldset>
{:else}<p><Icon name="warning" /> {tr(sys.dockerError ?? '')}</p>{/if}
{:catch e}<p><Icon name="warning" /> {e.message}</p>{/await}
