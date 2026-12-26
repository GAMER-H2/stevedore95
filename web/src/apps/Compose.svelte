<script lang="ts">
  import { get, put, q } from '../lib/api'
  import { choose, showError } from '../lib/dialogs.svelte'
  import { follow } from '../lib/jobs.svelte'
  import type { JobView } from '../lib/types'
  import type { Win } from '../lib/wm.svelte'
  interface Source { compose: string; env: string }
  let { win, name }: { win: Win; name: string } = $props()
  let saved = $state<Source>({ compose: '', env: '' })
  let src = $state<Source>({ compose: '', env: '' })
  let tab = $state<'compose' | 'env'>('compose')
  let ready = $state(false)
  let busy = $state(false)
  let error = $state('')
  const dirty = $derived(src.compose !== saved.compose || src.env !== saved.env)

  $effect(() => {
    get<Source>('/stacks/' + q(name)).then((s) => ((saved = s), (src = { ...s }), (ready = true)), (e) => (error = e.message))
  })
  $effect(() => {
    win.beforeClose = async () => {
      if (!dirty) return true
      const b = await choose(`Save changes to ${name}?`, 'Compose Editor', ['Save', "Don't save", 'Cancel'], 'warning')
      return b === "Don't save" || (b === 'Save' && (await save(false)))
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
  function key(e: KeyboardEvent) {
    const el = e.currentTarget as HTMLTextAreaElement
    if (e.key === 'Tab' && !e.shiftKey && !e.altKey) {
      e.preventDefault()
      el.setRangeText('  ', el.selectionStart, el.selectionEnd, 'end')
      el.dispatchEvent(new Event('input', { bubbles: true }))
    }
    if ((e.ctrlKey || e.metaKey) && e.key === 's') {
      e.preventDefault()
      save(false)
    }
  }
</script>

<div class="toolbar">
  <button class={['tool', { on: tab === 'compose' }]} onclick={() => (tab = 'compose')}>compose.yaml</button>
  <button class={['tool', { on: tab === 'env' }]} onclick={() => (tab = 'env')}>.env</button>
</div>
{#if error}<p class="body">{error}</p>
{:else if tab === 'compose'}<textarea class="grow" bind:value={src.compose} onkeydown={key} disabled={!ready} spellcheck="false" wrap="off" aria-label="Compose file"></textarea>
{:else}<textarea class="grow" bind:value={src.env} onkeydown={key} disabled={!ready} spellcheck="false" wrap="off" aria-label="Environment file"></textarea>{/if}
<div class="row end" style="padding: 6px">
  <span class="grow muted">Files are checked by Docker before they replace the old ones.</span>
  <button disabled={!dirty || busy} onclick={() => save(false)}>Save</button>
  <button class="default" disabled={!ready || busy} onclick={() => save(true)}>Save & Apply</button>
</div>
