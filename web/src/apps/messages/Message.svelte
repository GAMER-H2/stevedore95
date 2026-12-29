<script lang="ts">
  // One message, from a user or an agent.
  import { verb } from '../../lib/agents'
  import { api, post } from '../../lib/api'
  import { confirm, showError } from '../../lib/dialogs.svelte'
  import { openPath } from '../../lib/files.svelte'
  import { locale, t, tr } from '../../lib/i18n'
  import { agentColours, authorOf, colourOf, emojis, mine, person, picture, usualColour, type Said } from '../../lib/messages.svelte'
  import { isAdmin, session } from '../../lib/session.svelte'
  import { openOnce } from '../../lib/windows/wm.svelte'
  import Face from '../../ui/Face.svelte'
  import Icon from '../../ui/Icon.svelte'
  import Markdown from '../../ui/Markdown.svelte'
  import { showMenu, type MenuItem } from '../../ui/menu.svelte'
  import { server } from '../../lib/state.svelte'
  import Emoji from './Emoji.svelte'
  import Name from './Name.svelte'
  let { m, base, go, joined, dark, root, lit }: { m: Said; base: string; go: (channel: string, thread?: number) => void; joined?: boolean; dark?: boolean; /** The first one of the thread that is open. */ root?: boolean; lit?: boolean } = $props()
  let answered = $state(false)
  const own = $derived(mine(m))
  const compact = $derived(!!server.settings?.messagesCompact)
  const time = $derived(new Date(m.time).toLocaleTimeString(locale, { hour: '2-digit', minute: '2-digit' }))

  type Part = string | { emoji: string } | { at: string; colour?: string; me: boolean }
  /** Finds emojis and the names after an @ in plain text. */
  function parts(text: string): Part[] {
    const names = (m.mentions ?? []).map((x) => x.name.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')).sort((a, b) => b.length - a.length)
    return text.split(new RegExp(`(:[a-z0-9]+:${names.length ? `|@(?:${names.join('|')})(?![\\p{L}\\p{N}_])` : ''})`, 'giu')).map((s) => {
      if (s[0] === ':' && emojis.has(s.slice(1, -1).toLowerCase())) return { emoji: s.slice(1, -1).toLowerCase() }
      const x = s[0] === '@' && m.mentions?.find((x) => x.name.toLowerCase() === s.slice(1).toLowerCase())
      return x ? { at: s, colour: x.agent ? agentColours[x.agent] : person(x.user)?.colour || usualColour(x.user!), me: x.user === session.user?.id } : s
    })
  }
  const only = $derived(/^(\s*:[a-z0-9]+:){1,5}\s*$/.test(m.text ?? ''))

  const act = (op: string) => post(`${base}/${m.n}/${op}`).catch(showError)
  async function answer(op: string) {
    answered = true
    await act(op)
    answered = false
  }
  async function remove() {
    if (await confirm(m.replies ? t`Delete this message and its thread?` : t`Delete this message?`, t`Delete Message`, t`Delete`, 'warning')) await api('DELETE', `${base}/${m.n}`).catch(showError)
  }
  const menu = (): MenuItem[] => [
    ...(m.thread || root ? [] : [{ label: m.replies ? t`Open Thread` : t`Reply in Thread`, bold: true, run: () => go(m.channel, m.n) }]),
    { label: m.pinned ? t`Unpin` : t`Pin to Channel`, run: () => act(m.pinned ? 'unpin' : 'pin') },
    ...(m.text && navigator.clipboard ? [{ label: t`Copy`, run: () => navigator.clipboard.writeText(m.text!).catch(showError) }] : []),
    null,
    { label: t`Delete...`, disabled: !own && !isAdmin(), run: remove },
  ]
  const states = { ask: '', allowed: t`allowed`, refused: t`not allowed` }
</script>

{#snippet words(text: string)}{#each parts(text) as p, i (i)}{#if typeof p === 'string'}{p}{:else if 'emoji' in p}<Emoji name={p.emoji} big={only} />{:else}<b class={{ me: p.me }} style:color={p.colour}>{p.at}</b>{/if}{/each}{/snippet}

<!-- svelte-ignore a11y_no_static_element_interactions -->
<div class={['said', { joined: joined && !compact, compact, dark, lit }]} data-n={m.n} oncontextmenu={(e) => (getSelection()?.isCollapsed === false && !(e.target as Element).closest('img')) || showMenu(e, menu())}>
  {#if !compact}<span class="face">{#if joined}{:else if m.agent}<Icon name="agent" size={32} />{:else}<Face user={person(m.by) as never} size={32} />{/if}</span>{/if}
  <div class="grow what">
    {#if compact}<span class="first" title={time}><Name name={authorOf(m) + ':'} colour={colourOf(m)} bot={!!m.agent} /></span>
    {:else if !joined}<div class="head"><Name name={authorOf(m)} colour={colourOf(m)} bot={!!m.agent} /><span class="muted">{time}</span>{#if m.pinned}<span class="muted">{t`Pinned`}</span>{/if}</div>{/if}
    {#if m.failed}<p class="row"><Icon name="error" /><span class="grow selectable">{tr(m.text!)}</span></p>
    {:else if m.text}<Markdown text={m.text} {words} file={openPath} />{/if}
    {#if m.image}{#await picture(m.image) then src}<img class="picture" {src} alt={t`Picture`} draggable="false" />{:catch}<p class="muted">{t`This picture can't be shown.`}</p>{/await}{/if}
    {#if m.asked}
      <div class="ask">
        <p>{t`May I do this?`} <span class="muted">{verb(m.asked.tool)}{states[m.asked.state] && `, ${states[m.asked.state]}`}</span></p>
        {#if m.asked.reason}<p class="selectable">{m.asked.reason}</p>{/if}
        <pre class="selectable">{m.asked.text}</pre>
        {#if m.asked.state === 'ask'}
          {#if own}<div class="row wrap"><button class="default" disabled={answered} onclick={() => answer('allow')}>{t`Allow`}</button><button disabled={answered} title={t`Until the agent has finished this answer`} onclick={() => answer('always')}>{t`Allow all for now`}</button><button disabled={answered} onclick={() => answer('refuse')}>{t`Don't allow`}</button></div>
          {:else}<p class="muted">{t`Waiting for ${person(m.agent!.for)?.name ?? ''}`}</p>{/if}
        {/if}
      </div>
    {/if}
    {#if m.opened && own}<button onclick={() => Object.assign(openOnce('agents').props, { thread: m.opened, folder: '' })}>{t`Open in Agents`}</button>{/if}
    {#if m.replies && !root}<button class="tool replies" onclick={() => go(m.channel, m.n)}>{m.replies === 1 ? t`1 reply` : t`${m.replies} replies`}</button>{/if}
  </div>
</div>

<style>
  .said { display: flex; gap: 8px; padding: 5px 12px; } .said.joined, .said.compact { padding-top: 3px; padding-bottom: 3px; } .dark { background: var(--stripe); } .lit { background: var(--tip); color: var(--tip-text); }
  .face { width: 32px; flex: none; } .what { display: flex; flex-direction: column; align-items: flex-start; gap: 2px; } .what > :global(.md) { max-width: 100%; }
  .head { display: flex; flex-wrap: wrap; align-items: baseline; gap: 2px 8px; } p { margin: 0; } .me { background: var(--tip); padding: 0 1px; }
  .compact .what { display: block; min-width: 0; } .first { float: left; margin-right: 5px; } .compact .what > :global(* + *) { margin-top: 2px; } .compact .what > .first + :global(*) { margin-top: 0; } .compact .first + :global(.md) > :global(:is(ul, ol, blockquote):first-child) { clear: left; }
  .compact .ask { padding-top: 0; }
  .compact .replies { clear: left; display: block; }
  .picture { max-width: 100%; height: auto; box-shadow: var(--thin); image-rendering: pixelated; }
  .ask { max-width: 100%; display: flex; flex-direction: column; gap: 5px; padding: 2px 0 4px; } .ask button { min-width: 0; }
  pre { margin: 0; padding: 4px 6px; max-height: 160px; overflow: auto; background: var(--face); color: var(--text); box-shadow: var(--thin); }
  .replies, .replies.tool:not(:disabled):active { padding: 1px 0; min-height: 16px; color: var(--link); text-decoration: underline; box-shadow: none; }
</style>
