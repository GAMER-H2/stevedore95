<script lang="ts">
  // The settings of Messages.
  import { alert, showError } from '../../lib/dialogs.svelte'
  import { t } from '../../lib/i18n'
  import { canPush, nameColours, usualColour } from '../../lib/messages.svelte'
  import { session } from '../../lib/session.svelte'
  import { saveSettings, server } from '../../lib/state.svelte'
  import { close, type Win } from '../../lib/windows/wm.svelte'
  let { win }: { win: Win } = $props()
  const s = server.settings!
  let form = $state({ messagesOff: s.messagesOff, messagesPush: s.messagesPush && canPush(), messagesForMe: s.messagesForMe, messagesNoAgents: s.messagesNoAgents, messagesCompact: s.messagesCompact, messagesDays: s.messagesDays, nameColour: s.nameColour })
  const usual = usualColour(session.user!.id)
  const shown = $derived(/^#[0-9a-f]{6}$/i.test(form.nameColour) ? form.nameColour : usual)

  /** The browser asks the user, once. */
  async function push(on: boolean) {
    form.messagesPush = on
    if (!on || (await Notification.requestPermission()) === 'granted') return
    form.messagesPush = false
    await alert(t`The browser doesn't allow notifications from this page. You can change that in its settings for this page.`, t`Notifications`, 'warning')
  }
  async function save(e: SubmitEvent) {
    e.preventDefault()
    try {
      await saveSettings({ ...server.settings!, ...form, nameColour: form.nameColour.trim().toLowerCase() })
      close(win)
    } catch (err) {
      showError(err, t`Messages Settings`)
    }
  }
</script>

<form class="body col" onsubmit={save}>
  <fieldset><legend>{t`New messages`}</legend>
    <label class="check"><input type="checkbox" bind:checked={() => !form.messagesOff, (on) => (form.messagesOff = !on)} />{t`Tell me with an icon in the taskbar`}</label>
    <div class="inner col">
      <label class="check"><input type="checkbox" disabled={form.messagesOff || !canPush()} bind:checked={() => form.messagesPush, push} />{t`Also show notifications of the browser`}</label>
      {#if !canPush()}<p class="muted">{t`Browsers only allow these on HTTPS pages.`}</p>{/if}
      <label class="check"><input type="radio" value={false} disabled={form.messagesOff} bind:group={form.messagesForMe} />{t`For all messages`}</label>
      <label class="check"><input type="radio" value={true} disabled={form.messagesOff} bind:group={form.messagesForMe} />{t`Only for messages with @${session.user!.name}`}</label>
      <label class="check"><input type="checkbox" disabled={form.messagesOff} bind:checked={form.messagesNoAgents} />{t`Not for messages to and from agents`}</label>
    </div>
  </fieldset>
  <fieldset><legend>{t`Chat`}</legend>
    <label class="check"><input type="checkbox" bind:checked={form.messagesCompact} />{t`Compact view, without pictures of users`}</label>
    <div class="row other"><label for="d{win.id}">{t`Agents I call remember:`}</label><select id="d{win.id}" bind:value={form.messagesDays}>{#each [1, 3, 7, 14, 30] as n (n)}<option value={n}>{n === 1 ? t`#memory 1 day` : t`#memory ${n} days`}</option>{/each}</select></div>
  </fieldset>
  <fieldset><legend>{t`Colour of my name`}</legend>
    <div class="row wrap">{#each nameColours as c (c)}<button type="button" class={['swatch', { on: shown === c }]} style:background={c} aria-label={t`Colour ${c}`} onclick={() => (form.nameColour = c)}></button>{/each}</div>
    <div class="row other"><label for="c{win.id}">{t`Other:`}</label><input id="c{win.id}" type="text" size="8" maxlength="7" placeholder={usual} bind:value={form.nameColour} /><input type="color" aria-label={t`Other:`} bind:value={() => shown, (c) => (form.nameColour = c)} /><b class="readable name" style:color={shown}>{session.user!.name}</b></div>
  </fieldset>
  <span class="grow"></span>
  <div class="row end"><button class="default">{t`OK`}</button><button type="button" onclick={() => close(win)}>{t`Cancel`}</button></div>
</form>

<style>
  .body { gap: 10px; } fieldset { margin: 0; } .inner { gap: 6px; margin: 6px 0 0 18px; } p { margin: 0 0 0 18px; } .other { margin-top: 8px; }
  .swatch, .swatch:not(:disabled):active { min-width: 0; width: 24px; height: 22px; padding: 0; box-shadow: var(--sunken); } .swatch.on { outline: 2px solid #000; outline-offset: 1px; }
  .name { background: var(--field); padding: 2px 6px; box-shadow: var(--thin); overflow: hidden; text-overflow: ellipsis; }
</style>
