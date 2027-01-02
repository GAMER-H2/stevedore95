<script lang="ts">
  // "Agents": conversations with AI agents that work in a sandbox or on the server.
  import { busy, openWith, placeOf, stateNames, threadMenu } from '../../lib/agents'
  import { get } from '../../lib/api'
  import { date } from '../../lib/format'
  import { t } from '../../lib/i18n'
  import { d } from '../../lib/look/scale.svelte'
  import { play } from '../../lib/sounds.svelte'
  import { poll } from '../../lib/state.svelte'
  import type { Agents, Thread } from '../../lib/types'
  import type { Win } from '../../lib/windows/wm.svelte'
  import Icon from '../../ui/Icon.svelte'
  import type { IconName } from '../../ui/icons'
  import { showMenu } from '../../ui/menu.svelte'
  import Conversation from './Conversation.svelte'
  import NewThread from './NewThread.svelte'
  let { win, thread = '', folder , drafts: typed }: { win: Win; /** What was written and not sent. */ drafts?: Record<string, string>; /** Empty for a new one. */ thread?: string; folder?: string } = $props()
  let o = $state<Agents | null>(null)
  let error = $state('')
  let search = $state('')
  let archive = $state(false)
  let width = $state(0)
  /** On a narrow window, the list and the conversation take turns. */
  // svelte-ignore state_referenced_locally
  let list = $state(!folder)
  // svelte-ignore state_referenced_locally
  let drafts = $state<Record<string, string>>(typed ?? {})
  // svelte-ignore state_referenced_locally
  win.keep = () => ({ thread, folder, drafts })
  const narrow = $derived(width > 0 && width < d(560))
  const x = $derived(o?.threads.find((y) => y.id === thread))

  let before = new Map<string, Thread['state']>()
  async function load() {
    try {
      const now = await get<Agents>('/agents')
      for (const y of now.threads) {
        const was = before.get(y.id)
        if (was === y.state || !was) continue
        if (y.state === 'waiting') play('question')
        else if (y.state === 'failed') play('error')
        else if (y.state === 'idle' && (was === 'working' || was === 'waiting')) play('done')
      }
      before = new Map(now.threads.map((y) => [y.id, y.state]))
      o = now
      error = ''
    } catch (e) {
      error = (e as Error).message
    }
  }
  $effect(() => poll(load, 4000))
  $effect(() => {
    win.title = x ? `${x.title} - ${t`Agents`}` : t`Agents`
  })
  // Another window can ask for a folder while this one is open.
  $effect(() => {
    if (folder) list = false
  })
  function show(id: string) {
    Object.assign(win.props, { thread: id, folder: '' })
    list = false
  }
  const groups = $derived.by(() => {
    const words = search.toLowerCase().split(/\s+/).filter(Boolean), out = new Map<string, { name: string; threads: Thread[] }>()
    for (const y of o?.threads ?? []) {
      if (y.archived !== archive || !words.every((w) => `${y.title} ${y.folder} ${placeOf(y)}`.toLowerCase().includes(w))) continue
      const key = !y.mine ? ':shared' : y.server ? ':server' : y.folder || ':own'
      if (!out.has(key)) out.set(key, { name: y.mine ? placeOf(y) : t`Shared with you`, threads: [] })
      out.get(key)!.threads.push(y)
    }
    return [...out].sort(([a], [b]) => +(a === ':shared') - +(b === ':shared'))
  })
  const signs: Partial<Record<Thread['state'], IconName>> = { waiting: 'question', failed: 'error' }
</script>

{#if !o}<div class="body">{error || t`Loading...`}</div>
{:else}
  <div class="toolbar">
    {#if narrow && !list}<button class="tool" onclick={() => (list = true)}>{t`Back`}</button>{/if}
    <button class={['tool', { on: !thread && !(narrow && list) }]} onclick={() => show('')}>{t`New conversation`}</button>
    {#if x && !(narrow && list)}<span class="sep"></span>
      {#if x.mine}<button class="tool" onclick={(e) => showMenu(e, openWith(x, o!))}>{t`Open with`}</button>{/if}
      <button class="tool" onclick={(e) => showMenu(e, threadMenu(x, o!, () => show(x.id), load).slice(1))}>{t`Actions`}</button>{/if}
  </div>
  <div class="split" bind:clientWidth={width}>
    {#if !narrow || list}
      <div class={['side col', { only: narrow }]}>
        <input type="text" bind:value={search} placeholder={t`Search`} aria-label={t`Search`} />
        <div class="sunken grow threads">
          {#each groups as [key, g] (key)}
            <div class="group" title={key.startsWith('/') ? key : undefined}><Icon name={key === ':server' ? 'computer' : key === ':shared' ? 'user' : 'folder'} /><b>{g.name}</b></div>
            {#each g.threads as y (y.id)}
              <button class={['tool thread', { sel: y.id === thread }]} onclick={() => show(y.id)} oncontextmenu={(e) => showMenu(e, threadMenu(y, o!, () => show(y.id), load))} title="{y.title}&#10;{y.mine ? '' : `${y.owner}, `}{stateNames[y.state]}, {date(y.updated)}">
                <span class="grow name readable">{y.title}</span>{#if y.shared?.length}<Icon name="share" />{/if}{#if signs[y.state]}<Icon name={signs[y.state]!} />{:else if busy(y)}<Icon name="hourglass" />{/if}</button>
            {/each}
          {:else}<p class="none muted">{search ? t`Nothing found.` : archive ? t`The archive is empty.` : t`No conversations yet.`}</p>{/each}
        </div>
        <label class="check"><input type="checkbox" bind:checked={archive} />{t`Show the archive`}</label>
      </div>
    {/if}
    {#if !narrow || !list}
      <div class="main col">
        {#if thread}{#key thread}<Conversation id={thread} {o} {drafts} gone={() => show('')} changed={load} />{/key}
        {:else}{#key folder}<NewThread {win} {o} {folder} {drafts} changed={load} done={(y) => (show(y.id), load())} />{/key}{/if}
      </div>
    {/if}
  </div>
{/if}

<style>
  .split { flex: 1; min-height: 0; display: flex; gap: 6px; padding: 2px 6px 6px; }
  .side { width: 200px; flex: none; gap: 5px; } .side.only { width: auto; flex: 1; } .main { flex: 1; min-width: 0; }
  .threads { overflow: auto; padding: 2px; } .group { display: flex; align-items: center; gap: 5px; padding: 5px 4px 3px; } .group b { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .thread { width: 100%; justify-content: flex-start; text-align: left; padding: 3px 4px 3px 24px; color: var(--field-text); } .thread:not(:disabled):active { padding: 3px 4px 3px 24px; }
  .thread.sel { background: var(--select); color: var(--select-text); } .name { overflow: hidden; text-overflow: ellipsis; }
</style>
