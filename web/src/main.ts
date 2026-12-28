import { mount } from 'svelte'
import './ui/win95.css'
import { start } from './lib/i18n'

const app = document.getElementById('app')!
// The language comes first: every other file has texts, or picks fonts by it.
start().then(() => Promise.all([import('./App.svelte'), import('./lib/crisp'), import('./lib/scrollbars'), import('./lib/lists'), import('./lib/theme.svelte').then((t) => t.startTheme())])).then(([m, { keepCrisp }, { drawScrollbars }, { drawLists }]) => {
  keepCrisp(app)
  drawScrollbars(app)
  drawLists(app)
  mount(m.default, { target: app })
})
