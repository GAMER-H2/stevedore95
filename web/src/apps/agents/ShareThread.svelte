<script lang="ts">
  // Who else can see a conversation with an agent.
  import { t } from '../../lib/i18n'
  import { api } from '../../lib/api'
  import { showError } from '../../lib/dialogs.svelte'
  import type { Agents, Thread } from '../../lib/types'
  import { close, type Win } from '../../lib/windows/wm.svelte'
  import Icon from '../../ui/Icon.svelte'
  let { win, x, people, done }: { win: Win; x: Thread; people: Agents['people']; done: () => unknown } = $props()
  type How = '' | 'view' | 'part'
  // svelte-ignore state_referenced_locally
  let how = $state<Record<string, How>>(Object.fromEntries(people.map((p) => {
    const s = x.shared?.find((y) => y.user === p.id)
    return [p.id, s ? (s.part ? 'part' : 'view') : '']
  })))
  let busy = $state(false)
  const limited = $derived(x.access !== 'sandbox' && people.some((p) => !p.admin))

  async function save() {
    busy = true
    try {
      await api('PUT', `/agents/threads/${x.id}/shared`, { people: people.filter((p) => how[p.id]).map((p) => ({ user: p.id, part: how[p.id] === 'part' })) })
      done()
      close(win)
    } catch (e) {
      showError(e, x.title)
    }
    busy = false
  }
</script>

<div class="body col">
  <div class="row"><Icon name="share" size={32} /><p class="grow">{t`Choose who can see "${x.title}". Those who take part can also write to the agent, answer its questions and stop it.`}</p></div>
  <div class="sunken grow list-box">
    {#each people as p (p.id)}
      <label class="row person"><Icon name="user" /><span class="grow name">{p.name}</span>
        <select bind:value={how[p.id]}><option value="">{t`Not shared`}</option><option value="view">{t`Can view`}</option><option value="part" disabled={!p.admin && x.access !== 'sandbox'}>{t`Can take part`}</option></select></label>
    {/each}
  </div>
  <p class="muted">{limited ? t`Limited users can only take part in conversations in the sandbox.` : t`The agent keeps working with your account.`}</p>
  <div class="row end"><button class="default" disabled={busy} onclick={save}>{t`OK`}</button><button onclick={() => close(win)}>{t`Cancel`}</button></div>
</div>

<style>
  .body { gap: 8px; } p { margin: 0; } .list-box { min-height: 0; overflow: auto; padding: 4px; }
  .person { padding: 2px; } .name { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
</style>
