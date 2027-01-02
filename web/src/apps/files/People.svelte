<script lang="ts">
  // Who else has a text open, in the colours of their names.
  import { t } from '../../lib/i18n'
  import type { Someone } from '../../lib/texts.svelte'
  let { list }: { list: Someone[] } = $props()
  const MAX = 4
  /** Each person once, also with two windows. */
  const people = $derived([...new Map([...list].sort((a, b) => +b.away - +a.away).map((p) => [p.user, p])).values()].sort((a, b) => +a.away - +b.away || a.name.localeCompare(b.name)))
  const about = (p: Someone) => (p.away ? t`${p.name} (away)` : p.write ? p.name : t`${p.name} (read only)`)
</script>

<div class="people" role="group" aria-label={t`Also in this text`}>
  {#each people.slice(0, MAX) as p (p.user)}<span class={['one', { away: p.away }]} style:--who={p.colour} title={about(p)}>{p.name}</span>{/each}
  {#if people.length > MAX}<span class="more" title={people.slice(MAX).map(about).join(', ')}>+{people.length - MAX}</span>{/if}
</div>

<style>
  .people { display: flex; align-items: center; gap: 3px; min-width: 0; padding-right: 2px; }
  .one { max-width: 90px; padding: 1px 5px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; background: var(--who); color: #fff; box-shadow: var(--thin); }
  .one.away { background: none; color: var(--muted); box-shadow: inset 0 0 0 1px var(--who); }
</style>
