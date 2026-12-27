<script lang="ts">
  import { t } from '../lib/i18n'
  import Rich, { SLOT } from './Rich.svelte'
  import { weekdays } from '../lib/storage'
  import type { Schedule } from '../lib/types'
  let { value = $bindable(), hourly = true }: { value: Schedule; hourly?: boolean } = $props()
  const two = (n: number) => String(n).padStart(2, '0')
</script>

<span class="row wrap">
  <select bind:value={value.every} aria-label={t`How often`}>
    {#if hourly}<option value="hour">{t`Every hour`}</option>{/if}<option value="day">{t`Every day`}</option><option value="week">{t`Every week`}</option><option value="month">{t`Every month`}</option><option value="never">{t`Only by hand`}</option>
  </select>
  {#if value.every === 'week'}<select bind:value={value.weekday} aria-label={t`Day of the week`}>{#each weekdays as d, i (d)}<option value={i}>{d}</option>{/each}</select>{/if}
  {#if value.every === 'month'}<Rich text={t`on day ${SLOT}`}><select bind:value={() => value.day || 1, (d) => (value.day = d)} aria-label={t`Day of the month`}>{#each { length: 28 }, i}<option value={i + 1}>{i + 1}</option>{/each}</select></Rich>{/if}
  {#if value.every !== 'never'}<Rich text={t`at ${SLOT}`}>
    {#if value.every !== 'hour'}<select bind:value={value.hour} aria-label={t`Hour`}>{#each { length: 24 }, i}<option value={i}>{two(i)}</option>{/each}</select>{/if}:<select bind:value={value.minute} aria-label={t`Minute`}>{#each { length: 12 }, i}<option value={i * 5}>{two(i * 5)}</option>{/each}</select>
  </Rich>{/if}
</span>
