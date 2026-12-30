<script lang="ts">
  // What to do if a folder doesn't open by itself on this computer.
  import { t } from '../../lib/i18n'
  import { quiet, system } from '../../lib/mount.svelte'
  import { session } from '../../lib/session.svelte'
  import { close, type Win } from '../../lib/windows/wm.svelte'
  import Icon from '../../ui/Icon.svelte'
  import Rich, { SLOT } from '../../ui/Rich.svelte'
  let { win, name, url }: { win: Win; name: string; url: string } = $props()
  const plain = $derived(url.replace(/\/\/[^@/]*@/, '//'))
</script>

<div class="body col">
  <div class="row top"><Icon name="share" size={32} /><div class="grow">
    <p><Rich text={t`${SLOT} opens in the file manager of this computer. If the browser asks, allow it.`}><b>{name}</b></Rich></p>
    {#if url.startsWith('sftp:')}<p>{t`The first time, the file manager asks whether to trust this server. Allow that too.`}</p>{/if}
    <p>{t`Login:`} {t`${session.user?.name} and your Stevedore95 password`}</p>
  </div></div>
  <fieldset class="selectable"><legend>{t`If nothing opens`}</legend>
    {#if system === 'linux'}
      <p>{t`Run this once in a terminal of this computer, and open it again:`}</p>
      <pre class="sunken">xdg-mime default "$(xdg-mime query default inode/directory)" x-scheme-handler/{url.split(':')[0]}</pre>
      <p><Rich text={t`Or enter ${SLOT} in the file manager once, and let it remember the password.`}><b>{plain}</b></Rich></p>
    {:else}<p><Rich text={t`In Finder, choose Go, then Connect to Server, and enter ${SLOT}.`}><b>{plain}</b></Rich></p>{/if}
  </fieldset>
  <p class="muted">{system === 'mac' ? t`It stays until you eject it or restart. To have it back at each login, add it to Login Items in System Settings.` : t`It stays until you disconnect it or restart. To find it again, add it to the bookmarks of the file manager.`}</p>
  <span class="grow"></span>
  <label class="check"><input type="checkbox" bind:checked={quiet.get, quiet.set} />{t`Don't show this again`}</label>
  <div class="row end"><button onclick={() => (location.href = url)}>{t`Open again`}</button><button class="default" onclick={() => close(win)}>{t`Close`}</button></div>
</div>

<style>
  .body { gap: 8px; } p { margin: 0; } b { overflow-wrap: anywhere; } .top { align-items: flex-start; gap: 10px; } .top p + p, fieldset > * + * { margin-top: 6px; }
  fieldset { margin: 0; } pre { margin: 0; padding: 6px; white-space: pre-wrap; overflow-wrap: anywhere; }
</style>
