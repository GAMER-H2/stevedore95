import { svelte } from '@sveltejs/vite-plugin-svelte'
import { readFileSync, readdirSync } from 'node:fs'
import { defineConfig, type Plugin } from 'vite'
import { scaling, scalingMarkup } from './scale-css'

// PDF.js loads these while running: character maps, fonts and slower stand-ins for its compiled code.
const pdf = JSON.parse(readFileSync('node_modules/pdfjs-dist/package.json', 'utf8')) as { version: string }
const PDF = `assets/pdfjs-${pdf.version}/`
const pdfFiles: Plugin = {
  name: 'pdf-files',
  generateBundle() {
    for (const dir of ['cmaps', 'standard_fonts', 'wasm'])
      for (const f of readdirSync(`node_modules/pdfjs-dist/${dir}`))
        if (dir !== 'wasm' || /nowasm|JBIG2|OPENJPEG/.test(f)) this.emitFile({ type: 'asset', fileName: `${PDF}${dir}/${f}`, source: readFileSync(`node_modules/pdfjs-dist/${dir}/${f}`) })
  },
}

export default defineConfig({
  plugins: [scaling, svelte({ preprocess: [scalingMarkup] }), pdfFiles],
  define: { __PDF_FILES__: JSON.stringify('/' + PDF) },
  build: { assetsInlineLimit: 0, chunkSizeWarningLimit: 1200 },
  server: { proxy: { '/api': { target: 'http://127.0.0.1:9595', ws: true } } },
})
