<script lang="ts">
  import { t } from '../../lib/i18n'
  import { post } from '../../lib/api'
  import { showError } from '../../lib/dialogs.svelte'
  import { follow } from '../../lib/jobs.svelte'
  import type { Device, JobView } from '../../lib/types'
  import { close, type Win } from '../../lib/windows/wm.svelte'
  let { win, device: d, done }: { win: Win; device: Device; done: () => void } = $props()
  // svelte-ignore state_referenced_locally
  let target = $state('/mnt/' + (d.label?.toLowerCase().replace(/[^a-z0-9_-]+/g, '-').replace(/^-+/, '') || d.name))
  async function start(e: SubmitEvent) {
    e.preventDefault()
    try {
      const job = await post<JobView>('/disks/mount', { device: d.path, target })
      close(win)
      await follow(job)
      done()
    } catch (err) {
      showError(err, t`Mount`)
    }
  }
</script>

<form class="body col" onsubmit={start}>
  <p>{t`${d.path} will appear as a folder on the server, now and at every startup. Nothing on it is changed.`}</p>
  <div class="form"><label for="t{win.id}">{t`Folder:`}</label><input id="t{win.id}" type="text" bind:value={target} /></div>
  <p class="muted" style="margin-top: 10px">{t`If this disk ever goes missing, the server still starts. The empty folder is write-protected, so apps can't fill up the system disk by mistake.`}</p>
  <span class="grow"></span>
  <div class="row end"><button class="default">{t`Mount`}</button><button type="button" onclick={() => close(win)}>{t`Cancel`}</button></div>
</form>
