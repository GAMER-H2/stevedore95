<script lang="ts">
  import { icons, type IconName } from './icons'
  let { name, size = 16 }: { name: IconName; size?: number } = $props()
</script>

<svg width={size} height={size} viewBox="0 0 32 32" shape-rendering="crispEdges" aria-hidden="true">{@html icons[name]}</svg>

<style>
  svg { display: inline-block; flex: none; vertical-align: middle; }
</style>
