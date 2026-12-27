<script lang="ts">
  // Everything on the server that needs attention, and where else to send it.
  import { t, tr } from '../lib/i18n'
  import Rich, { SLOT } from '../ui/Rich.svelte'
  import { get, post, put } from '../lib/api'
  import { alert, showError } from '../lib/dialogs.svelte'
  import { date } from '../lib/format'
  import type { Alert, Notify } from '../lib/types'
  import Icon from '../ui/Icon.svelte'
  interface Reply { alerts: Alert[]; notify: Notify; passwordSet: boolean; checked: boolean }
  let data = $state<Reply | null>(null)
  let form = $state<Notify | null>(null)
  let tab = $state(t`Alerts`)
  let busy = $state(false)
  const load = () => get<Reply>('/alerts').then((r) => ((data = r), (form ??= { ...r.notify, smtpPort: r.notify.smtpPort || 587 })), showError)
  async function run(fn: () => Promise<unknown>) {
    busy = true
    await fn().catch((e) => showError(e, t`Alerts`))
    busy = false
  }
  load().then(() => {
    if (data && !data.checked) check()
  })
  const check = () => run(async () => (data = await post<Reply>('/alerts/check')))
  const dismiss = (a: Alert) => run(async () => (await post('/alerts/dismiss', { id: a.id }), await load()))
  const save = (e: SubmitEvent) => {
    e.preventDefault()
    run(async () => (await put('/alerts/notify', form), await load(), alert(t`Saved.`, t`Alerts`)))
  }
  const test = () => run(async () => (await post('/alerts/test', form), alert(t`A test alert was sent.`, t`Alerts`)))
</script>

<div class="col all">
  <div class="tabs">{#each [t`Alerts`, t`Phone and email`] as x (x)}<button class={{ sel: tab === x }} onclick={() => (tab = x)}>{x}</button>{/each}</div>
  <div class="panel body col">
    {#if !data || !form}<p>{t`Checking...`}</p>
    {:else if tab === t`Alerts`}
      <div class="sunken grow items">
        {#each data.alerts as a (a.id)}
          <div class={['item', { dim: a.dismissed }]}><Icon name={a.level === 'error' ? 'error' : 'warning'} size={32} /><div class="grow selectable"><b>{tr(a.title)}</b><br />{tr(a.text)}<br /><span class="muted">{t`Since ${date(a.since)}`}</span></div>
            {#if !a.dismissed}<button disabled={busy} onclick={() => dismiss(a)}>{t`Dismiss`}</button>{/if}</div>
        {:else}<p class="row fine"><Icon name="info" size={32} /> {busy ? t`Checking...` : data.checked ? t`Everything looks fine.` : t`Not checked yet.`}</p>{/each}
      </div>
      <div class="row"><span class="grow muted">{t`Disks, backups, protection and file sharing are checked all the time.`}</span><button disabled={busy} onclick={check}>{t`Check now`}</button></div>
    {:else}
      <form class="col grow" onsubmit={save}>
        <fieldset><legend>{t`Phone`}</legend>
          <p><Rich text={t`Install the free ${SLOT} app and subscribe to a topic with a name nobody would guess. Then enter its address here.`}><a href="https://ntfy.sh" target="_blank" rel="noreferrer">ntfy</a></Rich></p>
          <input class="wide" type="text" bind:value={form.ntfy} placeholder="https://ntfy.sh/my-server-k3x9w" aria-label={t`ntfy address`} spellcheck="false" /></fieldset>
        <fieldset><legend>{t`Email`}</legend>
          <div class="form">
            <label for="ah">{t`Mail server:`}</label><span class="row"><input id="ah" class="grow" type="text" bind:value={form.smtpHost} placeholder="smtp.example.com" />{t`port`} <input type="number" min="1" max="65535" bind:value={form.smtpPort} aria-label={t`Port`} style="width: 60px" /></span>
            <label for="au">{t`User name:`}</label><input id="au" type="text" bind:value={form.smtpUser} autocomplete="off" />
            <label for="ap">{t`Password:`}</label><input id="ap" type="password" bind:value={form.smtpPassword} autocomplete="new-password" placeholder={data.passwordSet ? t`leave empty to keep it` : ''} />
            <label for="af">{t`From:`}</label><input id="af" type="text" bind:value={form.from} />
            <label for="at">{t`To:`}</label><input id="at" type="text" bind:value={form.to} />
          </div></fieldset>
        <label class="check"><input type="checkbox" bind:checked={form.quiet} />{t`Only send serious problems`}</label>
        <span class="grow"></span>
        <div class="row end"><button type="button" disabled={busy} onclick={test}>{t`Send a test`}</button><button class="default" disabled={busy}>{t`Save`}</button></div>
      </form>
    {/if}
  </div>
</div>

<style>
  .all { flex: 1; padding: 6px; } .panel { gap: 8px; } .items { overflow: auto; padding: 4px; } p { margin: 0 0 6px; }
  .item { display: flex; gap: 10px; align-items: flex-start; padding: 6px 4px; border-bottom: 1px solid var(--face); } .fine { padding: 10px; gap: 10px; } .wide { width: 100%; }
</style>
