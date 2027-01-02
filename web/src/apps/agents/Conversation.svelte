<script lang="ts">
  // A conversation with an agent.
  import { accessNames, act, busy, edit, efforts, modelName, modelsAt, nameOf, serverMenu } from '../../lib/agents'
  import { get } from '../../lib/api'
  import type { ApiError } from '../../lib/api'
  import { confirm } from '../../lib/dialogs.svelte'
  import { composing } from '../../lib/keyboard'
  import { t } from '../../lib/i18n'
  import { isAdmin } from '../../lib/session.svelte'
  import { scale } from '../../lib/look/scale.svelte'
  import type { Access, Agent, AgentItem, Agents, Thread } from '../../lib/types'
  import { showMenu } from '../../ui/menu.svelte'
  import Changes from './Changes.svelte'
  import Item from './Item.svelte'
  let { id, o, drafts, gone, changed }: { id: string; o: Agents; drafts: Record<string, string>; gone: () => void; changed: () => void } = $props()
  let x = $state<Thread | null>(null)
  let items = $state<AgentItem[]>([])
  let error = $state('')
  let tab = $state<'talk' | 'changes'>('talk')
  let sending = $state(false)
  let box = $state<HTMLElement>()
  let field = $state<HTMLTextAreaElement>()
  let below = true // it stays at the end, unless someone reads further up
  const agent = $derived(o.agents.find((a) => a.id === x?.agent))

  /** Of its own server for local models, if it has one. */
  let own = $state<Agent['models']>([])
  const at = $derived(x?.modelServer)
  const models = $derived(at ? own : (agent?.models ?? []))
  $effect(() => {
    own = []
    if (at && isAdmin()) modelsAt(at).then((list) => (own = list), () => {})
  })
  const host = (address: string) => address.replace(/^https?:\/\//, '')

  $effect(() => {
    const mine = id
    let over = false, rev = -1
    ;(async () => {
      while (!over) {
        try {
          const v = await get<Thread & { rev: number; items: AgentItem[] }>(`/agents/threads/${mine}?since=${rev}`)
          if (over) return
          const { items: news, rev: now, ...thread } = v
          if (rev < 0 || now < rev) items = news
          else for (const it of news) {
            const i = items.findIndex((y) => y.n === it.n)
            if (i < 0) items.push(it)
            else items[i] = it
          }
          rev = now
          if (thread.state !== x?.state) changed()
          x = thread
          error = ''
        } catch (e) {
          if (over) return
          if ((e as ApiError).status === 404) return gone()
          error = (e as Error).message
          await new Promise((r) => setTimeout(r, 2000))
        }
      }
    })()
    return () => (over = true)
  })
  $effect(() => {
    void [items.length, items.at(-1)?.text, items.at(-1)?.output, items.at(-1)?.state, x?.queue?.length, tab]
    if (below) box?.scrollTo(0, box.scrollHeight)
  })
  const scrolled = () => box && (below = box.scrollHeight - box.scrollTop - box.clientHeight < 40)

  async function send() {
    const text = drafts[id]?.trim()
    if (!text || sending || !x) return
    sending = true
    below = true
    drafts[id] = '' // the next message can be typed meanwhile
    if (!(await act(x, 'send', { text }))) drafts[id] = [text, drafts[id]].filter(Boolean).join('\n')
    sending = false
    field?.focus()
  }
  function key(e: KeyboardEvent) {
    // On a phone, Enter makes a new line, as there is no other way to get one.
    if (e.key !== 'Enter' || e.shiftKey || composing(e) || scale.touch) return
    e.preventDefault()
    send()
  }
  async function access(to: Access) {
    if (to === 'full' && !(await confirm(t`Give the agent full access to the server?\n\nIt can then do anything without asking, also as root. What it runs as root is written to the system log.`, t`Full Access`, t`Allow`, 'warning'))) return
    if (await edit(x!, { access: to })) x!.access = to
  }
</script>

{#if !x}<div class="body">{error || t`Loading...`}</div>
{:else}
  <div class="tabs"><button class={{ sel: tab === 'talk' }} onclick={() => (tab = 'talk')}>{t`Conversation`}</button><button class={{ sel: tab === 'changes' }} onclick={() => (tab = 'changes')}>{t`Changes`}</button></div>
  <div class="panel col grow page">
    {#if tab === 'changes'}<Changes {x} />
    {:else}
      <div class="sunken grow talk" bind:this={box} onscroll={scrolled}>
        {#each items as it (it.n)}<Item {x} {it} />{/each}
        {#each x.queue ?? [] as text, i (i)}<p class="muted">{t`Sent when the agent has finished:`} {text}</p>{/each}
        {#if x.state === 'working'}<p class="muted" role="status">{t`Working...`}</p>{/if}
        {#if error}<p class="muted">{error}</p>{/if}
      </div>
      {#if !x.part}<p class="muted look">{t`${x.owner} shared this conversation with you. You can only look at it.`}</p>
      {:else}<form class="col say" onsubmit={(e) => (e.preventDefault(), send())}>
        <div class="row"><textarea bind:this={field} class="grow readable" rows="3" bind:value={() => drafts[id] ?? '', (v) => (drafts[id] = v)} onkeydown={key} aria-label={t`Message`} placeholder={t`Message to the agent`}></textarea>
          <div class="col keys"><button class="default" disabled={sending || !drafts[id]?.trim()}>{t`Send`}</button>{#if busy(x)}<button type="button" onclick={() => act(x!, 'stop')}>{t`Stop`}</button>{/if}</div></div>
        <div class="row wrap choices">
          <span class="muted">{agent ? nameOf(agent) : x.agent}</span>
          {#if !x.mine}<span class="muted">{x.model && modelName(agent, x.model)}</span><span class="muted">{accessNames[x.access]}</span><span class="muted">{t`Shared by ${x.owner}`}</span>
          {:else}{#if x.agent === 'local' && isAdmin()}<button type="button" class="server" title={x.modelServer || o.modelServer} onclick={(e) => showMenu(e, serverMenu(x!, o))}>{t`Server: ${host(x.modelServer || o.modelServer) || t`not set`}`}</button>{/if}
          <select aria-label={t`Model`} value={x.model} onchange={async (e) => { const model = e.currentTarget.value; if (await edit(x!, { model })) x!.model = model }}>
            {#if x.agent !== 'local'}<option value="">{t`Usual model`}</option>{/if}
            {#each models as m (m.id)}<option value={m.id}>{m.name}</option>{/each}
            {#if x.model && !models.some((m) => m.id === x!.model)}<option value={x.model}>{modelName(agent, x.model)}</option>{/if}</select>
          <select aria-label={t`Effort`} value={x.effort} onchange={async (e) => { const effort = e.currentTarget.value; if (await edit(x!, { effort })) x!.effort = effort }}>{#each efforts as [v, name] (v)}<option value={v}>{t`Effort: ${name}`}</option>{/each}</select>
          {#if x.access === 'sandbox' || !isAdmin()}<span class="muted">{accessNames[x.access]}</span>
          {:else}<select aria-label={t`Access`} bind:value={() => x!.access, access}>{#each ['ask', 'full'] as const as a (a)}<option value={a}>{accessNames[a]}</option>{/each}</select>{/if}{/if}
        </div>
      </form>{/if}
    {/if}
  </div>
{/if}

<style>
  .page { min-height: 0; padding: 2px; }
  .talk { overflow: auto; padding: 8px; margin: 6px 6px 0; display: flex; flex-direction: column; gap: 8px; min-height: 60px; } p { margin: 0; overflow-wrap: anywhere; }
  .talk > :global(*) { flex: none; }
  .look { flex: none; padding: 8px; } .say { flex: none; padding: 6px; gap: 6px; } .say > .row { align-items: stretch; } .say > .choices { align-items: center; } textarea { min-width: 0; }
  .keys { gap: 4px; } .choices select, .server { max-width: 170px; } .server { min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
</style>
