import { svelte } from '@sveltejs/vite-plugin-svelte'
import { readFileSync, readdirSync, rmSync, writeFileSync } from 'node:fs'
import { gzipSync } from 'node:zlib'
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

// A page that is still open after an update finds out by this that it is older than the server.
const BUILD = Date.now().toString(36)
const build: Plugin = {
  name: 'build',
  generateBundle() {
    this.emitFile({ type: 'asset', fileName: 'build.txt', source: BUILD })
  },
}

// The program holds and sends these compressed. What gets hardly any smaller stays as it is.
const packed: Plugin = {
  name: 'packed',
  apply: 'build',
  closeBundle() {
    for (const f of readdirSync('dist', { recursive: true, withFileTypes: true })) {
      const path = `${f.parentPath}/${f.name}`
      if (!f.isFile() || f.name.endsWith('.gz')) continue
      const raw = readFileSync(path), small = gzipSync(raw, { level: 9 })
      if (small.length > raw.length * 0.9) continue
      writeFileSync(path + '.gz', small)
      rmSync(path)
    }
  },
}

export default defineConfig({
  plugins: [scaling, svelte({ preprocess: [scalingMarkup] }), pdfFiles, build, packed],
  define: { __PDF_FILES__: JSON.stringify('/' + PDF), __BUILD__: JSON.stringify(BUILD) },
  build: { assetsInlineLimit: 0, chunkSizeWarningLimit: 1200 },
  server: { proxy: { '/api': { target: 'http://127.0.0.1:9595', ws: true } } },
})
