import { mount } from 'svelte'
import './ui/win95.css'
import { start } from './lib/i18n'
import { followFingers } from './lib/touch'

const app = document.getElementById('app')!
followFingers() // before anything else listens
// The language comes first: every other file has texts, or picks fonts by it.
start().then(() => Promise.all([import('./App.svelte'), import('./lib/look/crisp'), import('./lib/look/scrollbars'), import('./lib/look/lists'), import('./lib/look/theme.svelte').then((t) => t.startTheme())])).then(([m, { keepCrisp }, { drawScrollbars }, { drawLists }]) => {
  keepCrisp(app)
  drawScrollbars(app)
  drawLists(app)
  mount(m.default, { target: app })
})
