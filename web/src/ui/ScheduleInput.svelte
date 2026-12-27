<script lang="ts">
  import { weekdays } from '../lib/storage'
  import type { Schedule } from '../lib/types'
  let { value = $bindable(), hourly = true }: { value: Schedule; hourly?: boolean } = $props()
  const two = (n: number) => String(n).padStart(2, '0')
</script>

<span class="row wrap">
  <select bind:value={value.every} aria-label="How often">
    {#if hourly}<option value="hour">Every hour</option>{/if}<option value="day">Every day</option><option value="week">Every week</option><option value="month">Every month</option><option value="never">Only by hand</option>
  </select>
  {#if value.every === 'week'}on <select bind:value={value.weekday} aria-label="Day of the week">{#each weekdays as d, i (d)}<option value={i}>{d}</option>{/each}</select>{/if}
  {#if value.every === 'month'}on day <select bind:value={() => value.day || 1, (d) => (value.day = d)} aria-label="Day of the month">{#each { length: 28 }, i}<option value={i + 1}>{i + 1}</option>{/each}</select>{/if}
  {#if value.every !== 'never'}at
    {#if value.every !== 'hour'}<select bind:value={value.hour} aria-label="Hour">{#each { length: 24 }, i}<option value={i}>{two(i)}</option>{/each}</select>{/if}:<select bind:value={value.minute} aria-label="Minute">{#each { length: 12 }, i}<option value={i * 5}>{two(i * 5)}</option>{/each}</select>
  {/if}
</span>
