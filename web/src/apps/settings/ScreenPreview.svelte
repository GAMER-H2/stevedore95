<script lang="ts">
  // The small screen above the settings that change how the desktop looks.
  import Background from '../../desktop/Background.svelte'
  import type { Settings } from '../../lib/types'
  import { wm } from '../../lib/windows/wm.svelte'
  let { look }: { look: Settings } = $props()
  const scale = $derived(Math.min(170 / wm.area.w, 108 / wm.area.h))
</script>

<div class="preview"><div class="crt"><div class="scr" style:width="{Math.round(wm.area.w * scale)}px" style:height="{Math.round(wm.area.h * scale)}px"><div class="full pattern-{look.pattern}" style:background-color={look.background} style:width="{wm.area.w}px" style:height="{wm.area.h}px" style:scale={scale}>
  <Background look={look} w={wm.area.w} h={wm.area.h} preview /></div></div></div></div>

<style>
  .preview { display: grid; place-items: center; margin-bottom: 10px; }
  .crt { padding: 10px 10px 14px; background: var(--face); box-shadow: var(--raised); }
  .scr { position: relative; display: grid; place-items: center; overflow: hidden; background: #000; }
  .full { position: absolute; }
</style>
