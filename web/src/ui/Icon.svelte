<script lang="ts">
  import { iconFit } from '../lib/scale'
  import { d, scale } from '../lib/scale.svelte'
  import { icons, type IconName } from './icons'
  import { icons16 } from './icons16'
  let { name, size = 16 }: { name: IconName; size?: number } = $props()
  const f = $derived(iconFit(size, scale.u))
  const px = $derived(f.px / scale.line)
  const gap = $derived(d(size) - px), half = $derived(Math.floor(gap / 2))
</script>

<svg width={px} height={px} style:margin="{half}px {gap - half}px {gap - half}px {half}px" viewBox="0 0 {f.art} {f.art}" shape-rendering={f.sharp ? 'crispEdges' : 'auto'} aria-hidden="true">{@html (f.art === 16 && icons16[name]) || icons[name]}</svg>

<style>
  svg { display: inline-block; flex: none; vertical-align: middle; }
</style>
