<script lang="ts">
  import { t } from '../../lib/i18n'
  import type { PDFDocumentProxy, RenderTask } from 'pdfjs-dist/legacy/build/pdf.mjs'
  import { scale as display } from '../../lib/look/scale.svelte'
  let { doc, n, first, scale, root }: { doc: PDFDocumentProxy; n: number; first: { w: number; h: number }; scale: number; root: HTMLElement } = $props()
  const MAX = 12_000_000 // pixels; more than this fails on phones
  // svelte-ignore state_referenced_locally
  let size = $state.raw(first)
  let el = $state<HTMLElement>()
  let near = $state(false)

  $effect(() => {
    if (!el) return
    const o = new IntersectionObserver((e) => (near = e.at(-1)!.isIntersecting), { root, rootMargin: '700px 0px' })
    o.observe(el)
    return () => o.disconnect()
  })
  $effect(() => {
    if (!el || !near) return void el?.replaceChildren() // give the memory back
    const s = scale
    let task: RenderTask | undefined
    let live = true
    const timer = setTimeout(async () => {
      try {
        const page = await doc.getPage(n)
        const v = page.getViewport({ scale: 96 / 72 })
        if (!live) return
        if (v.width !== size.w || v.height !== size.h) size = { w: v.width, h: v.height }
        const sharp = Math.min(display.u, Math.sqrt(MAX / (v.width * s * v.height * s)))
        const viewport = page.getViewport({ scale: (96 / 72) * s * sharp })
        const canvas = document.createElement('canvas')
        canvas.width = Math.ceil(viewport.width)
        canvas.height = Math.ceil(viewport.height)
        task = page.render({ canvas, viewport })
        await task.promise
        if (live) el!.replaceChildren(canvas)
      } catch {} // cancelled, or a damaged page stays white
    }, 40)
    return () => {
      live = false
      clearTimeout(timer)
      task?.cancel()
    }
  })
</script>

<div class="page" bind:this={el} role="img" aria-label={t`Page ${n}`} style:width="{size.w * scale}px" style:height="{size.h * scale}px"></div>

<style>
  .page { flex: none; margin: 0 auto; background: #fff; box-shadow: 0 0 0 1px #000, 3px 3px 0 #0006; }
  .page :global(canvas) { display: block; width: 100%; height: 100%; }
</style>
