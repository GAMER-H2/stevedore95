<script lang="ts">
  // The messages of a channel or thread, with what is pinned and the threads above them.
  import { tick, untrack } from 'svelte'
  import { get, post, q } from '../../lib/api'
  import { showError } from '../../lib/dialogs.svelte'
  import { locale, t } from '../../lib/i18n'
  import { agentColours, authorOf, colourOf, chat, listen, mine, short, type Page, type Said } from '../../lib/messages.svelte'
  import { isAdmin } from '../../lib/session.svelte'
  import { wm, type Win } from '../../lib/windows/wm.svelte'
  import Message from './Message.svelte'
  import Name from './Name.svelte'
  import Say from './Say.svelte'
  let { win, channel, thread, at, drafts, go }: { win: Win; channel: string; thread: number; at: number; drafts: Record<string, string>; go: (channel: string, thread?: number, at?: number) => void } = $props()
  // svelte-ignore state_referenced_locally
  const base = '/messages/channels/' + q(channel)
  let page = $state<Page | null>(null)
  let error = $state('')
  let box = $state<HTMLElement>()
  let lit = $state(0)
  let shift = $state(0) // so that each message keeps its shade when older ones come above it
  let below = $state(true) // it stays at the end, unless someone reads further up
  /** Those that think, not those that wait for an answer. */
  const working = $derived(chat.working.filter((w) => w.channel === channel && w.thread === thread && !page?.messages.some((m) => m.asked?.state === 'ask' && m.agent!.for === w.agent.for && m.agent!.model === w.agent.model && m.agent!.kind === w.agent.kind)))

  let missed: Said[] = [] // what arrives while the page is on its way
  async function load(from = 0) {
    missed = []
    try {
      page = await get<Page>(`${base}?thread=${thread}&from=${from}`)
      error = ''
      missed.forEach(put)
    } catch (e) {
      error = (e as Error).message
    }
  }
  async function older() {
    const p = page!, high = box!.scrollHeight - box!.scrollTop
    const more = await get<Page>(`${base}?thread=${thread}&before=${p.messages[0]?.n ?? 0}`).catch(showError)
    if (!more || p !== page) return
    p.messages.unshift(...more.messages)
    shift += more.messages.length
    p.more = more.more
    await tick()
    box!.scrollTop = box!.scrollHeight - high
  }
  function put(m: Said) {
    if (!page || (m.thread ?? 0) !== thread) return
    const i = page.messages.findIndex((x) => x.n === m.n)
    if (m.deleted) return void (i >= 0 && page.messages.splice(i, 1))
    if (i >= 0) page.messages[i] = m
    else if (m.n > (page.messages.at(-1)?.n ?? 0)) page.messages.push(m)
  }
  // svelte-ignore state_referenced_locally
  load(at)
  $effect(() => listen((v) => {
    if (v.reset) return void load()
    const here = v.messages.filter((m) => m.channel === channel)
    missed.push(...here)
    here.forEach(put)
    if (!page) return
    const first = here.find((m) => m.n === thread)
    if (first?.deleted) go(channel)
    else if (first) page.first = first
    if (here.length && !thread) get<Page>(base).then((p) => page && ((page.pinned = p.pinned), (page.threads = p.threads)), () => {})
  }))

  // To the end, or to the message that was asked for.
  $effect(() => {
    void [page?.messages.at(-1)?.n, page?.messages.at(-1)?.asked?.state, working.length]
    if (page && untrack(() => below && !at)) box?.scrollTo(0, box.scrollHeight)
  })
  $effect(() => {
    if (at && untrack(() => page)) void find(at)
  })
  $effect(() => {
    if (page) untrack(() => at && find(at))
  })
  async function find(n: number) {
    if (n !== thread && !page?.messages.some((m) => m.n === n)) {
      win.props.at = 0
      if (!page?.more) return
      await load(n)
    }
    await tick()
    box?.querySelector(`[data-n="${n}"]`)?.scrollIntoView({ block: 'center' })
    win.props.at = 0
    lit = n
    setTimeout(() => (lit = 0), 1600)
  }
  const scrolled = () => box && (below = box.scrollHeight - box.scrollTop - box.clientHeight < 40)

  // What is on the screen counts as read.
  let marked = 0
  let seen = $state(!document.hidden)
  $effect(() => {
    const look = () => (seen = !document.hidden)
    document.addEventListener('visibilitychange', look)
    return () => document.removeEventListener('visibilitychange', look)
  })
  $effect(() => {
    const n = page?.messages.at(-1)?.n ?? 0
    if (n <= marked || !below || !seen || win.min || wm.active !== win.id) return
    marked = n
    post(base + '/read', { thread, n }).catch(() => (marked = 0))
  })

  const day = (iso: string) => new Date(iso).toLocaleDateString(locale, { weekday: 'long', day: 'numeric', month: 'long' })
  /** Messages in a row from the same author share one heading. */
  const follows = (m: Said, b?: Said) => !!b && authorOf(b) === authorOf(m) && b.by === m.by && !m.asked && !b.asked && day(b.time) === day(m.time) && +new Date(m.time) - +new Date(b.time) < 300_000
  const strip = $derived(thread || !page ? [] : [...page.pinned.map((m) => ({ m, kind: t`Pinned`, unread: false })), ...page.threads.map((m) => ({ m, kind: t`Thread`, unread: m.unread }))])
</script>

{#if strip.length}
  <div class="sunken strip">
    {#each strip as { m, kind, unread } (kind + m.n)}
      <button class={['tool top', { unread }]} onclick={() => (kind === t`Thread` ? go(channel, m.n) : go(channel, m.thread, m.n))}><span class="muted">{kind}</span><span class="grow line readable"><Name name={authorOf(m) + ':'} colour={m.agent && colourOf(m)} bot={!!m.agent} /> {short(m)}</span>{#if kind === t`Thread`}<span class="muted">{m.replies}</span>{/if}</button>
    {/each}
  </div>
{/if}
<div class="sunken grow feed" bind:this={box} onscroll={scrolled} onloadcapture={() => below && box?.scrollTo(0, box.scrollHeight)}>
  {#if error}<p class="muted">{error}</p>
  {:else if !page}<p class="muted">{t`Loading...`}</p>
  {:else}
    {#if page.first}<Message m={page.first} {base} {go} root lit={lit === page.first.n} /><hr />{/if}
    {#if page.more}<div><button class="mini" onclick={older}>{t`Older messages`}</button></div>{/if}
    {#each page.messages as m, i (m.n)}
      {const b = $derived(page.messages[i - 1])}
      {#if !b || day(b.time) !== day(m.time)}<div class="day muted"><span>{day(m.time)}</span></div>{/if}
      <Message {m} {base} {go} joined={follows(m, b)} dark={(i + shift) % 2 === 1} lit={lit === m.n} />
    {:else}<p class="muted">{thread ? t`No replies yet.` : t`No messages yet. Say hello!`}</p>{/each}
    {#each working as w (w.id)}
      <p class="muted row" role="status"><span><Name name={authorOf({ agent: w.agent } as Said)} colour={agentColours[w.agent.kind]} bot /> {t`is thinking...`}</span>{#if mine(w) || isAdmin()}<button class="mini" onclick={() => post('/messages/stop/' + w.id).catch(showError)}>{t`Stop`}</button>{/if}</p>
    {/each}
  {/if}
</div>
<Say {channel} {thread} {drafts} sent={(m) => ((below = true), put(m))} />

<style>
  .strip { flex: none; max-height: 64px; overflow: auto; padding: 2px; }
  .top, .top:not(:disabled):active { width: 100%; justify-content: flex-start; gap: 6px; min-height: 19px; padding: 1px 5px; text-align: left; color: var(--field-text); } .top.unread { font-weight: 700; }
  .line { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .feed { overflow: auto; padding: 6px var(--edge); min-height: 60px; overflow-anchor: none; } .feed > p, .feed > div:not(.day) { margin: 6px 10px; } .feed > hr { margin: 4px 0; }
  .day { display: flex; align-items: center; gap: 8px; margin: 8px 10px 4px; } .day::before, .day::after { content: ''; flex: 1; height: 1px; background: var(--shadow); }
</style>
