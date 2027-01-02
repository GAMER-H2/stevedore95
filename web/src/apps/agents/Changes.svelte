<script lang="ts">
  // What an agent changed in a Git project, and bringing it further.
  import { act, busy } from '../../lib/agents'
  import { get } from '../../lib/api'
  import { alert, confirm, prompt } from '../../lib/dialogs.svelte'
  import { diffs } from '../../lib/diff'
  import { t } from '../../lib/i18n'
  import { isAdmin } from '../../lib/session.svelte'
  import type { AgentChanges, Thread } from '../../lib/types'
  import Diff from './Diff.svelte'
  let { x }: { x: Thread } = $props()
  let c = $state<AgentChanges | null>(null)
  let error = $state('')
  let working = $state(false)
  let shut = $state<Record<string, boolean>>({})
  const files = $derived(diffs(c?.diff ?? ''))
  const idle = $derived(x.mine && !busy(x) && !working)
  const kinds = { new: t`new`, deleted: t`deleted`, renamed: t`renamed`, changed: '' }

  async function load() {
    try {
      c = await get<AgentChanges>(`/agents/threads/${x.id}/changes`)
      error = ''
    } catch (e) {
      error = (e as Error).message
    }
  }
  // Again whenever the agent has finished something.
  $effect(() => void (x.state, x.updated, load()))

  async function does(op: string, body = {}, then?: () => unknown) {
    working = true
    const ok = await act(x, op, body)
    working = false
    if (ok) await then?.()
    await load()
  }
  async function commit() {
    const text = await prompt(t`What changed?`, t`Commit`, x.title)
    if (text) await does('commit', { text })
  }
  async function merge() {
    const open = c!.open ? '\n\n' + t`Changes that aren't in a commit are left out.` : ''
    if (await confirm(t`Merge the work of the agent into ${c!.into || t`the project`}?` + open, t`Merge`, t`Merge`)) await does('merge')
  }
  async function push(ask: boolean) {
    // Opened by the click, as browsers block a page that comes later.
    const page = ask ? window.open('', '_blank') : null
    let ok = false
    await does('push', {}, () => (ok = true))
    if (ok && page) [page.opener, page.location.href] = [null, c!.request]
    else page?.close()
  }
</script>

{#if error}<div class="body selectable">{error}</div>
{:else if !c}<div class="body">{t`Loading...`}</div>
{:else if !c.git}<div class="body">{t`This folder isn't a Git project, so its changes can't be shown.`}</div>
{:else}
  <div class="row wrap head">
    <span class="grow">{#if c.branch}{t`Branch:`} <b class="selectable">{c.branch}</b>{/if}{#if x.branch && c.commits}, {c.commits === 1 ? t`1 commit` : t`${c.commits} commits`}{/if}{#if c.open}, {c.open === 1 ? t`1 file not in a commit` : t`${c.open} files not in a commit`}{/if}</span>
    <button disabled={!idle || !c.open} onclick={commit}>{t`Commit...`}</button>
    {#if x.branch}<button disabled={!idle || !c.commits} onclick={merge}>{t`Merge...`}</button>
      {#if x.access === 'sandbox'}<button disabled={!idle || !c.commits} title={t`Puts the commits into the project as a branch, without merging it`} onclick={() => does('save', {}, () => alert(t`The project now has the branch ${c!.branch}.`, t`Save Branch`))}>{t`Save branch`}</button>{/if}{/if}
    {#if isAdmin() && c.remote}<button disabled={!idle || (!!x.branch && !c.commits)} onclick={() => push(false)}>{t`Push`}</button>
      {#if c.request && x.branch}<button disabled={!idle || !c.commits} title={t`Pushes the branch and opens the page for a pull request`} onclick={() => push(true)}>{t`Pull request`}</button>{/if}{/if}
  </div>
  <div class="sunken grow files">
    {#each files as f (f.name)}
      <button class="tool file" aria-expanded={!shut[f.name]} onclick={() => (shut[f.name] = !shut[f.name])}><span class="mark">{shut[f.name] ? '+' : '-'}</span><span class="grow name">{f.name}</span>{#if kinds[f.kind]}<span class="muted">{kinds[f.kind]}</span>{/if}<span class="plus">+{f.plus}</span><span class="minus">-{f.minus}</span></button>
      {#if !shut[f.name] && f.lines.length}<Diff lines={f.lines} />{/if}
    {:else}<p class="none muted">{t`Nothing has changed.`}</p>{/each}
    {#if c.cut}<p class="none">{t`The rest is too long to show.`}</p>{/if}
  </div>
{/if}

<style>
  .head { padding: 6px; } .head > button { min-width: 0; } .head > .grow { min-width: 160px; overflow-wrap: anywhere; }
  .files { overflow: auto; padding: 2px; margin: 0 6px 6px; } .files > :global(.diff) { margin: 0 2px 6px; }
  .file { width: 100%; justify-content: flex-start; gap: 8px; text-align: left; color: var(--field-text); } .name { overflow: hidden; text-overflow: ellipsis; font-family: var(--plain), Arial, sans-serif; }
  .mark { width: 8px; flex: none; }
  .plus { color: #008000; } .minus { color: #c00000; }
</style>
