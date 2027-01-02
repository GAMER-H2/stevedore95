<script lang="ts">
  // Where users are logged in, with the windows that stay open there.
  import { t } from '../../lib/i18n'
  import { api, get } from '../../lib/api'
  import { confirm, showError } from '../../lib/dialogs.svelte'
  import { date } from '../../lib/format'
  import { isAdmin, session } from '../../lib/session.svelte'
  import { poll } from '../../lib/state.svelte'
  import type { SessionView, Settings } from '../../lib/types'
  let { form = $bindable(), id }: { form: Settings; id: number } = $props()
  let list = $state<SessionView[]>([])
  let picked = $state('')
  const x = $derived(list.find((s) => s.id === picked))
  const load = async () => void (list = await get<SessionView[]>('/sessions'))
  $effect(() => poll(load, 5000))

  async function end() {
    const lost = [...x!.running, ...x!.unsaved.map((p) => p || t`Untitled`)]
    const text = (x!.user === session.user?.id ? t`End the session in ${x!.name}?` : t`End the session of ${x!.userName} in ${x!.name}?`) + '\n\n' + t`It is logged off, and its windows and terminals close.` + (lost.length ? '\n\n' + t`This is lost: ${lost.join(', ')}` : '')
    if (!(await confirm(text, t`End Session`, t`End`, 'warning'))) return
    await api('DELETE', `/sessions/${x!.id}`).catch(showError)
    load().catch(() => {})
  }
</script>

<fieldset><legend>{t`Sessions`}</legend>
  {#if isAdmin()}
    <label class="check"><input type="checkbox" bind:checked={() => !form.endSessions, (on) => (form.endSessions = !on)} />{t`Windows and terminals stay open when the browser is closed`}</label>
    <div class="row days"><label for="d{id}">{t`End sessions that nobody came back to:`}</label><select id="d{id}" bind:value={form.sessionDays} disabled={form.endSessions}>{#each [1, 7, 30, 90] as n (n)}<option value={n}>{n === 1 ? t`After 1 day` : t`After ${n} days`}</option>{/each}<option value={-1}>{t`#session Never`}</option></select></div>
  {/if}
  <div class="sunken list-box"><table class="list"><thead><tr>{#if isAdmin()}<th>{t`User`}</th>{/if}<th>{t`Browser`}</th><th>{t`Last used`}</th><th>{t`In terminals`}</th></tr></thead><tbody>
    {#each list as s (s.id)}
      <tr class={{ sel: picked === s.id }} onclick={() => (picked = s.id)}>
        {#if isAdmin()}<td>{s.userName}</td>{/if}<td>{s.name}{s.current ? t` (this one)` : ''}</td><td>{s.here ? t`Open now` : date(s.seen)}</td><td>{s.running.join(', ')}</td></tr>
    {/each}
  </tbody></table></div>
  <div class="row" style="margin-top: 8px"><button disabled={!x || x.current || !x.may} onclick={end}>{t`End...`}</button></div>
</fieldset>

<style>
  .list-box { max-height: 180px; margin-top: 8px; } .days { margin: 8px 0 0 20px; }
</style>
