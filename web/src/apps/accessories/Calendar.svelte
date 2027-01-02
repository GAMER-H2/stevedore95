<script lang="ts">
  import { locale, t } from '../../lib/i18n'
  import { untrack } from 'svelte'
  import { get } from '../../lib/api'
  import { DAY, apart, month, utc, weekStart, zoneOffset, zones } from '../../lib/calendar'
  import { dateText, timeText } from '../../lib/clock'
  import { showError } from '../../lib/dialogs.svelte'
  import { d } from '../../lib/look/scale.svelte'
  import { saveSettings, server } from '../../lib/state.svelte'
  import { serverTime, time } from '../../lib/time.svelte'
  import { sizeTo, wm, type Win } from '../../lib/windows/wm.svelte'
  import Time from '../../ui/Time.svelte'
  let { win, shown }: { win: Win; /** The year and month from the last time. */ shown?: [number, number, boolean] } = $props()

  const start = weekStart(locale)
  const name = (o: Intl.DateTimeFormatOptions, at: Date) => at.toLocaleDateString(locale, { timeZone: 'UTC', ...o })
  const months = Array.from({ length: 12 }, (_, m) => name({ month: 'long' }, new Date(Date.UTC(2026, m, 1))))
  const weekdays = month(2026, 0, start).slice(0, 7)

  const today = $derived(Math.floor(+serverTime() / DAY) * DAY)
  let year = $state(untrack(() => shown?.[0] ?? serverTime().getUTCFullYear()))
  let m = $state(untrack(() => shown?.[1] ?? serverTime().getUTCMonth()))
  let whole = $state(untrack(() => shown?.[2] ?? false)) // the whole year
  // svelte-ignore state_referenced_locally
  win.keep = () => ({ shown: [year, m, whole] })
  function step(by: number) {
    const at = new Date(Date.UTC(whole ? year + by : year, whole ? m : m + by, 1))
    if (at.getUTCFullYear() >= 1583 && at.getUTCFullYear() <= 9999) [year, m] = [at.getUTCFullYear(), at.getUTCMonth()]
  }
  const goToday = () => ([year, m] = [serverTime().getUTCFullYear(), serverTime().getUTCMonth()])

  // It opens above the clock, and keeps to that corner when it grows for a year.
  let right = untrack(() => wm.area.w - d(4)), bottom = untrack(() => wm.area.h - d(4))
  function fit() {
    sizeTo(win, whole ? 644 : 372, whole ? 600 : 392)
    win.x = Math.max(0, right - win.w)
    win.y = Math.max(0, bottom - win.h)
  }
  untrack(() => shown || fit())
  function show(all: boolean) {
    if (all === whole) return
    right = win.x + win.w
    bottom = win.y + win.h
    whole = all
    fit()
  }

  let home = $state('')
  get<{ timezone: string }>('/system').then((s) => (home = s.timezone.replaceAll('_', ' ')), () => {})
  const text = (at: Date) => timeText(at, true, server.settings?.clock24 ?? true)
  const here = $derived(server.stats?.offset ?? 0)
  const other = $derived(server.settings?.otherZone ?? '')
  const there = $derived(other ? zoneOffset(time.now, other) : undefined)
  const away = $derived(new Date(time.now + (there ?? 0) * 1000))
  const pick = (otherZone: string) => saveSettings({ ...server.settings!, otherZone }).catch((e) => showError(e, t`Calendar`))
  const list = zones()
  // Days are a whole number of pixels large, to keep their text sharp.
  let boxW = $state(0), boxH = $state(0)
  const cell = $derived(Math.floor(boxW / 7)), row = $derived(Math.floor((boxH - d(20)) / 6))
  const known = $derived(!other || other === 'UTC' || list.some(([, l]) => l.some(([z]) => z === other)))
</script>

{#snippet days(at: number, short: boolean)}
  <table class={{ short }} style:width={short ? null : `${cell * 7}px`} style:--row={short ? null : `${row}px`}>
    <thead><tr>{#each weekdays as w (+w)}<th class="day" title={name({ weekday: 'long' }, w)}>{name({ weekday: short ? 'narrow' : 'short' }, w)}</th>{/each}</tr></thead>
    <tbody>{#each { length: 6 } as _, week (week)}<tr>{#each month(year, at, start).slice(week * 7, week * 7 + 7) as day (+day)}
      {#if day.getUTCMonth() === at}<td class={['day', { now: +day === today }]} aria-current={+day === today ? 'date' : undefined}>{day.getUTCDate()}</td>{:else}<td class="day out">{short ? '' : day.getUTCDate()}</td>{/if}{/each}</tr>{/each}</tbody>
  </table>
{/snippet}

<div class="body col">
  <div class="clocks">
    <fieldset><legend>{t`Server`}</legend>
      <div class="time"><Time text={text(serverTime())} /></div>
      <div>{dateText(serverTime(), 'dayDateYear')}</div>
      <div class="zone">{home || server.stats?.zone}</div>
      <div class="muted">{utc(here)}</div>
    </fieldset>
    <fieldset><legend>{t`Another time zone`}</legend>
      {#if there !== undefined}
        <div class="time"><Time text={text(away)} /></div>
        <div>{dateText(away, 'dayDateYear')}</div>
      {:else}<div class="time none">--:--</div><div class="muted">{other ? t`This browser doesn't know it` : t`Choose one below`}</div>{/if}
      <select class="zone" aria-label={t`Another time zone`} bind:value={() => other, pick}>
        <option value="">{t`(None)`}</option><option value="UTC">UTC</option>
        {#if !known}<option value={other}>{other}</option>{/if}
        {#each list as [area, places] (area)}<optgroup label={area}>{#each places as [zone, place] (zone)}<option value={zone}>{place}</option>{/each}</optgroup>{/each}
      </select>
      <div class="muted">{there === undefined ? '' : `${utc(there)}, ${apart(there - here)}`}</div>
    </fieldset>
  </div>
  <div class="row bar2">
    <button class="step" aria-label={whole ? t`Previous year` : t`Previous month`} onclick={() => step(-1)}><svg class="px" width="4" height="7"><path d="M3 0h1v7H3V6H2V5H1V4H0V3h1V2h1V1h1z" fill="currentColor" /></svg></button>
    {#if !whole}<select aria-label={t`Month`} bind:value={m}>{#each months as n, i (i)}<option value={i}>{n}</option>{/each}</select>{/if}
    <input type="number" aria-label={t`Year`} min="1583" max="9999" value={year} onchange={(e) => { const v = Math.round(+e.currentTarget.value); if (v >= 1583 && v <= 9999) year = v; e.currentTarget.value = String(year) }} />
    <button class="step" aria-label={whole ? t`Next year` : t`Next month`} onclick={() => step(1)}><svg class="px" width="4" height="7"><path d="M0 0h1v1h1v1h1v1h1v1H3v1H2v1H1v1H0z" fill="currentColor" /></svg></button>
    <button class="mini" onclick={goToday}>{t`Today`}</button>
    <span class="grow"></span>
    <button class={['mini', { on: !whole }]} aria-pressed={!whole} onclick={() => show(false)}>{t`Month`}</button><button class={['mini', { on: whole }]} aria-pressed={whole} onclick={() => show(true)}>{t`Year`}</button>
  </div>
  {#if whole}
    <div class="sunken year">{#each months as n, i (i)}<div><button class="name" title={t`Show this month`} onclick={() => ((m = i), show(false))}>{n}</button>{@render days(i, true)}</div>{/each}</div>
  {:else}
    <div class="sunken one"><div class="fill" bind:clientWidth={boxW} bind:clientHeight={boxH}>{@render days(m, false)}</div></div>
  {/if}
</div>

<style>
  .body { gap: 8px; }
  .clocks { display: grid; grid-template-columns: round(down, calc(50% - 4px), 1px) minmax(0, 1fr); gap: 8px; flex: none; }
  fieldset { margin: 0; padding: 6px 10px 8px; line-height: 16px; white-space: nowrap; }
  fieldset > div { overflow: hidden; text-overflow: ellipsis; min-height: 16px; }
  .time { font-size: 22px; line-height: 28px; white-space: pre; } .none { color: var(--shadow); }
  .zone { display: block; width: 100%; height: 21px; margin: 2px 0; } div.zone { line-height: 21px; }
  .bar2 { flex: none; gap: 4px; } .bar2 input { width: 52px; } .mini { min-width: 0; min-height: 21px; padding: 2px 8px; }
  .mini.on { padding: calc(2px + 1px) calc(8px - 1px) calc(2px - 1px) calc(8px + 1px); }
  .step { min-width: 0; width: 21px; min-height: 21px; padding: 0; }
  input { appearance: textfield; } input::-webkit-inner-spin-button { display: none; }
  .one { flex: 1; min-height: 0; padding: 2px; display: flex; } .fill { flex: 1; min-width: 0; overflow: hidden; background: linear-gradient(var(--shadow) 20px, transparent 0); }
  .year { flex: 1; min-height: 0; overflow: auto; padding: 6px; display: grid; grid-template-columns: repeat(auto-fill, calc(7 * 20px)); gap: 6px 10px; align-content: start; }
  .year button.name { width: 100%; min-width: 0; min-height: 18px; padding: 2px; box-shadow: none; background: var(--title); color: var(--title-text); font-weight: 700; outline-color: #fff; }
  table { border-collapse: collapse; table-layout: fixed; text-align: center; } .short { width: calc(7 * 20px); --row: 15px; }
  /* The text is as high as its row: centring it could leave it between two pixels. */
  th { height: 20px; line-height: 20px; padding: 0; font-weight: 400; color: #fff; } .short th { height: 16px; line-height: 16px; color: var(--shadow); box-shadow: inset 0 -1px var(--shadow); }
  td { height: var(--row); line-height: var(--row); padding: 0; }
  .out { color: #a0a0a0; } .now { background: var(--select); color: var(--select-text); }
  :global(.w420) .clocks { gap: 4px; }
</style>
