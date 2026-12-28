<script lang="ts">
  // Shows a PDF as a column of pages. Loaded with import(), as PDF.js is large.
  import { t } from '../../lib/i18n'
  import { GlobalWorkerOptions, getDocument, type PDFDocumentProxy } from 'pdfjs-dist/legacy/build/pdf.mjs'
  import worker from 'pdfjs-dist/legacy/build/pdf.worker.min.mjs?url'
  import { password } from '../../lib/dialogs.svelte'
  import PdfPage from './PdfPage.svelte'
  let { url, name, zoom, shown = $bindable(), page = $bindable(), pages = $bindable(), onerror }: {
    url: string; name: string; /** 0 fits the page to the window */ zoom: number; shown: number; page: number; pages: number; onerror: (e: Error) => void
  } = $props()

  GlobalWorkerOptions.workerSrc = worker
  const files = import.meta.env.DEV ? '/node_modules/pdfjs-dist/' : __PDF_FILES__
  let doc = $state.raw<PDFDocumentProxy>()
  let first = $state.raw({ w: 0, h: 0 })
  let box = $state<HTMLElement>()
  let width = $state(0)
  const scale = $derived(zoom || Math.max(0.1, Math.min(1.5, (width - 24) / (first.w || 800))))
  $effect(() => void (shown = scale))

  $effect(() => {
    const task = getDocument({
      url, cMapUrl: files + 'cmaps/', standardFontDataUrl: files + 'standard_fonts/', wasmUrl: files + 'wasm/',
      useWasm: false, // so the page's rules can keep forbidding compiled code
      disableAutoFetch: true, disableStream: true, // only load the pages that are looked at
    })
    let live = true
    task.onPassword = async (use: (p: string) => void, reason: number) => {
      const p = await password(reason === 2 ? t`That password didn't work.\n\nPassword for ${name}:` : t`${name} is protected.\n\nPassword:`, t`Preview`)
      if (!live) return
      if (p === null) onerror(new Error(t`This PDF needs a password.`))
      else use(p)
    }
    task.promise.then(async (d) => {
      const v = (await d.getPage(1)).getViewport({ scale: 96 / 72 })
      if (!live) return
      first = { w: v.width, h: v.height }
      pages = d.numPages
      page = 1
      doc = d
    }).catch((e) => live && onerror(e))
    return () => {
      live = false
      doc = undefined
      task.destroy()
    }
  })

  // Keep looking at the same place when the zoom changes.
  let at = 0
  $effect(() => {
    void scale
    if (box) box.scrollTop = at * box.scrollHeight
  })
  function scrolled() {
    if (!box) return
    at = box.scrollTop / box.scrollHeight
    const line = box.scrollTop + box.clientHeight / 3
    const list = box.children
    let n = 0
    while (n < list.length - 1 && (list[n + 1] as HTMLElement).offsetTop <= line) n++
    page = n + 1
  }
</script>

<!-- svelte-ignore a11y_no_noninteractive_tabindex -->
<div class="pages" bind:this={box} bind:clientWidth={width} onscroll={scrolled} tabindex="0" role="document" aria-label={name}>
  {#if doc && box}{#each { length: pages } as _, i (i)}<PdfPage {doc} n={i + 1} {first} {scale} root={box} />{/each}{:else}<p>{t`Loading...`}</p>{/if}
</div>

<style>
  .pages { position: absolute; inset: 2px; overflow: auto; display: flex; flex-direction: column; gap: 10px; padding: 10px; outline: 0; }
  p { margin: auto; color: #fff; }
</style>
