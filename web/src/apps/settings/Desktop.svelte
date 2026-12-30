<script lang="ts">
  // Settings > Desktop.
  import { dateStyles, dateText } from '../../lib/clock'
  import { languages, own, t } from '../../lib/i18n'
  import { SIZES } from '../../lib/look/scale'
  import { binName } from '../../lib/recycle.svelte'
  import { isAdmin } from '../../lib/session.svelte'
  import { server } from '../../lib/state.svelte'
  import type { Settings } from '../../lib/types'
  let { form = $bindable(), size = $bindable(), id }: { form: Settings; size: number; id: number } = $props()
  const icons: [string, string][] = [['computer', t`My Computer`], ...(isAdmin() ? [['ie', t`Internet Explorer`] as [string, string]] : []), ['bin', binName]]
  const today = new Date(Date.now() + server.skew + (server.stats?.offset ?? 0) * 1000)
</script>

<fieldset class="readable"><legend>{t`Language`}</legend>
  <select aria-label={t`Language`} bind:value={form.language}><option value="">{t`Automatic: ${languages[own()]!.name}`}</option>{#each Object.entries(languages) as [id, l] (id)}<option value={id}>{l.name}</option>{/each}</select></fieldset>
<fieldset><legend>{t`Size`}</legend>
  <div class="form"><label for="z{id}">{t`Size of everything:`}</label><select id="z{id}" bind:value={size}>{#each SIZES as v (v)}<option value={v}>{v * 100}%{v === 1 ? t` (Normal)` : ''}</option>{/each}</select>
    <span class="help">{t`Only for this browser. Zooming the browser works too: both keep text and icons sharp.`}</span></div></fieldset>
<fieldset data-section="clock"><legend>{t`Clock`}</legend>
  <div class="form"><label for="k{id}">{t`Date:`}</label><select id="k{id}" bind:value={form.clockDate}>{#each Object.keys(dateStyles) as s (s)}<option value={s}>{dateText(today, s) || t`(None)`}</option>{/each}</select></div>
  <label class="check" style="margin-top: 8px"><input type="checkbox" bind:checked={form.clock24} />{t`24-hour clock`}</label>
  <label class="check" style="margin-top: 8px"><input type="checkbox" bind:checked={form.clockSeconds} />{t`Show seconds`}</label></fieldset>
<fieldset data-section="icons"><legend>{t`Icons on the desktop`}</legend>
  {#each icons as [id, label], n (id)}
    <label class="check" style:margin-top={n ? '8px' : undefined}><input type="checkbox" bind:checked={() => !form.hiddenIcons.includes(id), (on) => (form.hiddenIcons = on ? form.hiddenIcons.filter((x) => x !== id) : [...form.hiddenIcons, id])} />{label}</label>
  {/each}
  <label class="check" style="margin-top: 8px"><input type="checkbox" bind:checked={form.hideNonWeb} />{t`Only show containers that have a web page`}</label></fieldset>
<fieldset><legend>{t`Files`}</legend>
  <label class="check"><input type="checkbox" bind:checked={() => !form.keepProgress, (on) => (form.keepProgress = !on)} />{t`Close the progress window by itself when files are copied, moved, deleted or uploaded`}</label></fieldset>
<fieldset data-section="windows"><legend>{t`Moving and resizing`}</legend>
  <label class="check"><input type="radio" name="d{id}" value="theme" bind:group={form.windowDrag} />{t`As the theme does it`}</label>
  <label class="check" style="margin-top: 8px"><input type="radio" name="d{id}" value="frame" bind:group={form.windowDrag} />{t`Show only an outline, like Windows 95`}</label>
  <label class="check" style="margin-top: 8px"><input type="radio" name="d{id}" value="full" bind:group={form.windowDrag} />{t`Show the window's contents`}</label></fieldset>
<fieldset><legend>{t`Auto tiling`}</legend>
  <label class="check"><input type="checkbox" bind:checked={form.tiling} />{t`Tile windows automatically`}</label>
  <p class="muted" style="margin: 8px 0 0">{t`Windows fill the screen without overlapping. A new window takes half of the one you are using. Drag a title bar onto another window to swap the two, and drag an edge to resize them. Small dialogs still float.`}</p></fieldset>
