<script lang="ts">
  import { themeIcon } from '../lib/look/theme.svelte'
  import { iconFit } from '../lib/look/scale'
  import { d, scale } from '../lib/look/scale.svelte'
  import { icons, type IconName } from './icons'
  import { icons16 } from './icons16'
  let { name, size = 16 }: { name: IconName; size?: number } = $props()
  const own = $derived(themeIcon(name, size))
  const f = $derived(iconFit(size, scale.u))
  const px = $derived(f.px / scale.line)
  const gap = $derived(d(size) - px), half = $derived(Math.floor(gap / 2))
</script>

{#if own}<img src={own} width={d(size)} height={d(size)} alt="" draggable="false" />{:else}<svg width={px} height={px} style:margin="{half}px {gap - half}px {gap - half}px {half}px" viewBox="0 0 {f.art} {f.art}" shape-rendering={f.sharp ? 'crispEdges' : 'auto'} aria-hidden="true">{@html (f.art === 16 && icons16[name]) || icons[name]}</svg>{/if}

<style>
  img, svg { display: inline-block; flex: none; vertical-align: middle; }
</style>
