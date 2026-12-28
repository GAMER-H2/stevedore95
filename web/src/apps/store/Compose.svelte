<script lang="ts">
  import { t } from '../../lib/i18n'
  import { get, put, q } from '../../lib/api'
  import { choose, showError } from '../../lib/dialogs.svelte'
  import { follow } from '../../lib/jobs.svelte'
  import type { JobView } from '../../lib/types'
  import type { Win } from '../../lib/windows/wm.svelte'
  import LazyEditor from '../../ui/LazyEditor.svelte'
  interface Source { compose: string; env: string }
  let { win, name, draft }: { win: Win; name: string; draft?: Source } = $props()
  let saved = $state<Source>({ compose: '', env: '' })
  let src = $state<Source>({ compose: '', env: '' })
  let tab = $state<'compose' | 'env'>('compose')
  let ready = $state(false)
  let busy = $state(false)
  let error = $state('')
  const dirty = $derived(src.compose !== saved.compose || src.env !== saved.env)

  $effect(() => {
    get<Source>('/stacks/' + q(name)).then((s) => ((saved = s), (src = { ...(draft ?? s) }), (ready = true)), (e) => (error = e.message))
  })
  // svelte-ignore state_referenced_locally
  win.keep = () => ({ name, draft: dirty ? src : undefined })
  $effect(() => {
    win.beforeClose = async () => {
      if (!dirty) return true
      const b = await choose(t`Save changes to ${name}?`, t`Compose Editor`, [t`Save`, t`Don't save`, t`Cancel`], 'warning')
      return b === t`Don't save` || (b === t`Save` && (await save(false)))
    }
  })
  async function save(deploy: boolean): Promise<boolean> {
    busy = true
    try {
      const sent = { ...src }
      const job = await put<JobView>('/stacks/' + q(name), { ...sent, deploy })
      saved = sent
      if (deploy) follow(job)
      return true
    } catch (e) {
      showError(e, name)
      return false
    } finally {
      busy = false
    }
  }
</script>

<div class="toolbar">
  <button class={['tool', { on: tab === 'compose' }]} onclick={() => (tab = 'compose')}>{t`compose.yaml`}</button>
  <button class={['tool', { on: tab === 'env' }]} onclick={() => (tab = 'env')}>{t`.env`}</button>
</div>
{#if error}<p class="body">{error}</p>
{:else if !ready}<div class="sunken grow" style="padding: 6px">{t`Loading...`}</div>
{:else}
  <!-- Both stay open, so undo survives switching between them. -->
  <div class={['tabbed', { away: tab !== 'compose' }]}><LazyEditor bind:value={src.compose} path="compose.yaml" label={t`Compose file`} onsave={() => save(false)} /></div>
  <div class={['tabbed', { away: tab !== 'env' }]}><LazyEditor bind:value={src.env} path=".env" label={t`Environment file`} onsave={() => save(false)} /></div>
{/if}
<div class="row end" style="padding: 6px">
  <span class="grow muted">{t`Files are checked by Docker before they replace the old ones.`}</span>
  <button disabled={!dirty || busy} onclick={() => save(false)}>{t`Save`}</button>
  <button class="default" disabled={!ready || busy} onclick={() => save(true)}>{t`Save & Apply`}</button>
</div>

<style>
  .tabbed { flex: 1; min-width: 0; min-height: 0; display: flex; }
  .away { display: none; }
</style>
