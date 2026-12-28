<script lang="ts">
  // Shown wherever a disk would be erased while the owner hasn't allowed that.
  import { t } from '../../lib/i18n'
  import { session } from '../../lib/session.svelte'
  import { setErasing } from '../../lib/storage'
  import Icon from '../../ui/Icon.svelte'
  let { unlocked }: { unlocked: () => void } = $props()
  const allow = async () => (await setErasing(true)) && unlocked()
</script>

<div class="lock"><Icon name="warning" size={32} /><span class="grow">{t`Erasing disks is locked on this server.`} {session.user?.role === 'owner' ? t`You can allow it, for yourself and other admins.` : t`Its owner can allow it in My Computer.`}</span>
  {#if session.user?.role === 'owner'}<button type="button" onclick={allow}>{t`Allow...`}</button>{/if}</div>

<style>.lock { display: flex; align-items: center; gap: 10px; padding: 8px; background: var(--tip); color: var(--tip-text); border: 1px solid var(--tip-line); }</style>
