<script lang="ts">
  // "Messages": channels in which everyone on the server writes to each other.
  import { api, post, q } from '../../lib/api'
  import { confirm, prompt, showError } from '../../lib/dialogs.svelte'
  import { t } from '../../lib/i18n'
  import { d } from '../../lib/look/scale.svelte'
  import { chat, listen, type Channel } from '../../lib/messages.svelte'
  import { isAdmin, session } from '../../lib/session.svelte'
  import { openOnce, type Win } from '../../lib/windows/wm.svelte'
  import { showMenu, type MenuItem } from '../../ui/menu.svelte'
  import Feed from './Feed.svelte'
  let { win, channel = 'general', thread = 0, at = 0 , drafts: typed }: { win: Win; /** What was written and not sent. */ drafts?: Record<string, string>; channel?: string; /** The message it begins with. */ thread?: number; /** The message to show. */ at?: number } = $props()
  let width = $state(0)
  let list = $state(false)
  // svelte-ignore state_referenced_locally
  let drafts = $state<Record<string, string>>(typed ?? {})
  // svelte-ignore state_referenced_locally
  win.keep = () => ({ channel, thread, drafts })
  const narrow = $derived(width > 0 && width < d(520))
  const go = (channel: string, thread = 0, at = 0) => ((list = false), Object.assign(win.props, { channel, thread, at }))

  $effect(() => listen((v) => {
    if (!v.channels.some((c) => c.name === channel)) go('general')
  }))
  $effect(() => {
    win.title = `#${channel} - ${t`Messages`}`
  })
  async function add() {
    const name = await prompt(t`Name of the new channel:`, t`New Channel`)
    if (name) await post<{ name: string }>('/messages/channels', { name }).then((r) => go(r.name), (e) => showError(e, t`New Channel`))
  }
  async function remove(c: Channel) {
    if (await confirm(t`Delete #${c.name}?\n\nAll messages in it are deleted for everyone.`, t`Delete Channel`, t`Delete`, 'warning')) await api('DELETE', '/messages/channels/' + q(c.name)).catch((e) => showError(e, t`Delete Channel`))
  }
  const menu = (c: Channel): MenuItem[] => [
    { label: t`Open`, bold: true, run: () => go(c.name) },
    null,
    { label: t`Delete Channel...`, disabled: c.name === 'general' || (!isAdmin() && c.by !== session.user?.id), run: () => remove(c) },
  ]
</script>

<div class="toolbar">
  {#if narrow && !list}<button class="tool" onclick={() => (list = true)}>{t`Channels`}</button>{/if}
  <button class="tool" onclick={add}>{t`New channel...`}</button>
  {#if thread && !(narrow && list)}<span class="sep"></span><button class="tool" onclick={() => go(channel)}>{t`Back to #${channel}`}</button>{/if}
  <span class="grow"></span>
  <button class="tool" onclick={() => openOnce('messageOptions')}>{t`Settings`}</button>
</div>
<div class="split" bind:clientWidth={width}>
  {#if !narrow || list}
    <div class={['sunken side', { only: narrow }]}>
      {#each chat.channels as c (c.name)}
        <button class={['tool channel', { sel: c.name === channel, unread: c.unread }]} onclick={() => go(c.name)} oncontextmenu={(e) => showMenu(e, menu(c))}><span class="grow name readable"># {c.name}</span>{#if c.unread}<span>{c.unread}</span>{/if}</button>
      {/each}
    </div>
  {/if}
  {#if !narrow || !list}
    <div class="main col">{#key `${channel}/${thread}`}<Feed {win} {channel} {thread} {at} {drafts} {go} />{/key}</div>
  {/if}
</div>

<style>
  .split { flex: 1; min-height: 0; display: flex; gap: 6px; padding: 2px 6px 6px; }
  .side { width: 150px; flex: none; overflow: auto; padding: 2px; } .side.only { width: auto; flex: 1; } .main { flex: 1; min-width: 0; gap: 6px; }
  .channel, .channel:not(:disabled):active { width: 100%; justify-content: flex-start; text-align: left; padding: 3px 5px; color: var(--field-text); }
  .channel.unread { font-weight: 700; } .channel.sel { background: var(--select); color: var(--select-text); } .name { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
</style>
