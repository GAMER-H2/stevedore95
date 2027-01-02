<script lang="ts">
  // One thing in a conversation: something that was said, or a tool that was used, with a question if there is one.
  import { act, busy, verb } from '../../lib/agents'
  import { t, tr } from '../../lib/i18n'
  import type { AgentItem, Thread } from '../../lib/types'
  import Icon from '../../ui/Icon.svelte'
  import Markdown from '../../ui/Markdown.svelte'
  import Diff from './Diff.svelte'
  let { x, it }: { x: Thread; it: AgentItem } = $props()
  let open = $state<boolean>()
  let sent = $state(false)
  let answers = $state<Record<string, string[]>>({})
  let own = $state<Record<string, string>>({})
  const asks = $derived(it.state === 'ask' ? it.asked : undefined)
  const shown = $derived(open ?? !!asks)
  const states: Record<string, string> = { running: t`running`, failed: t`failed`, refused: t`not allowed` }
  const short = $derived(it.tool === 'plan' || it.tool === 'question' ? '' : it.text.split('\n').find((l) => l.trim()) ?? '')
  const more = $derived(!!it.output || it.text.trim() !== short.trim())
  const given = (question: string) => own[question]?.trim() || (answers[question] ?? []).join(', ')
  const ready = $derived(!!asks?.questions?.every((c) => given(c.text)))

  async function answer(allow: boolean, always = false) {
    sent = true
    if (!(await act(x, 'answer', { item: it.n, allow, always, answers: Object.fromEntries((asks?.questions ?? []).map((c) => [c.text, given(c.text)])) }))) sent = false
  }
  function pick(question: string, option: string, many: boolean) {
    const now = answers[question] ?? []
    answers[question] = !many ? [option] : now.includes(option) ? now.filter((o) => o !== option) : [...now, option]
    own[question] = ''
  }
</script>

{#if it.kind === 'user'}<div class="user">{#if it.by || !x.mine}<b class="by">{it.by ?? x.owner}</b>{/if}<Markdown text={it.text} /></div>
{:else if it.kind === 'text'}<Markdown text={it.text} />
{:else if it.kind === 'note'}<p class="muted">{tr(it.text)}</p>
{:else if it.kind === 'error'}<p class="row bad"><Icon name="error" /><span class="grow selectable">{tr(it.text)}</span></p>
{:else}
  <div class="tool-item">
    <button class="tool line" aria-expanded={shown} disabled={!more} onclick={() => (open = !shown)}><span class="mark">{more ? (shown ? '-' : '+') : ''}</span><span class="muted">{verb(it.tool)}</span><span class="grow what">{short}</span>{#if states[it.state ?? '']}<span class={it.state === 'failed' ? 'minus' : 'muted'}>{states[it.state!]}</span>{/if}</button>
    {#if shown && !asks?.questions}
      {#if it.tool === 'plan' || it.tool === 'question'}<div class="inside"><Markdown text={it.text} /></div>
      {:else if it.text.trim() !== short.trim()}<pre class="selectable">{it.text}</pre>{/if}
      {#if it.output}{#if it.tool === 'edit'}<Diff lines={it.output.replace(/\n$/, '').split('\n')} />{:else}<pre class="selectable">{it.output}</pre>{/if}{/if}
    {/if}
    {#if asks && busy(x) && x.part}
      <div class="panel ask">
        {#if asks.questions}
          {#each asks.questions as c (c.text)}<div class="col one"><b class="selectable">{c.text}</b>
            {#each c.options ?? [] as o (o)}<label class="check"><input type={c.many ? 'checkbox' : 'radio'} name="{x.id}-{it.n}-{c.text}" checked={!own[c.text] && !!answers[c.text]?.includes(o)} onchange={() => pick(c.text, o, c.many)} />{o}</label>{/each}
            <input type="text" bind:value={own[c.text]} aria-label={t`Another answer`} placeholder={c.options?.length ? t`Another answer` : ''} /></div>{/each}
          <div class="row"><button class="default" disabled={sent || !ready} onclick={() => answer(true)}>{t`Answer`}</button><button disabled={sent} onclick={() => answer(false)}>{t`Skip`}</button></div>
        {:else}
          {#if asks.reason}<p class="selectable">{asks.reason}</p>{/if}
          <div class="row wrap"><Icon name="question" /><span>{t`Allow this?`}</span><button class="default" disabled={sent} onclick={() => answer(true)}>{t`Allow`}</button><button disabled={sent} title={t`Until the agent has finished this answer`} onclick={() => answer(true, true)}>{t`Allow all for now`}</button><button disabled={sent} onclick={() => answer(false)}>{t`Don't allow`}</button></div>
        {/if}
      </div>
    {/if}
  </div>
{/if}

<style>
  p { margin: 0; overflow-wrap: anywhere; }
  .user { align-self: flex-end; max-width: 85%; padding: 6px 8px; background: var(--face); color: var(--text); box-shadow: var(--thin); border-radius: var(--round); }
  .user :global(:is(code, pre)) { background: var(--field); color: var(--field-text); }
  .by { display: block; margin-bottom: 2px; }
  .bad { align-items: flex-start; }
  .tool-item { display: flex; flex-direction: column; min-width: 0; flex: none; }
  .line { justify-content: flex-start; width: 100%; min-height: 18px; padding: 1px 4px; text-align: left; } .line:disabled { color: inherit; text-shadow: none; }
  .line:not(:disabled):active { padding: 1px 4px; }
  .mark { width: 8px; flex: none; } .what { overflow: hidden; text-overflow: ellipsis; font: var(--mono-font-size)/var(--mono-line) var(--mono), monospace; }
  .minus { color: #c00000; }
  pre { margin: 2px 0 4px 17px; padding: 4px 6px; max-height: 220px; overflow: auto; background: var(--face); color: var(--text); box-shadow: var(--thin); }
  .inside { margin: 2px 0 4px 17px; } .tool-item > :global(.diff) { margin: 2px 0 4px 17px; max-height: 260px; }
  .ask { margin: 4px 0 4px 17px; padding: 8px; color: var(--text); display: flex; flex-direction: column; gap: 8px; } .ask button { min-width: 0; }
  .one { gap: 5px; }
</style>
