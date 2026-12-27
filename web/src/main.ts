import { mount } from 'svelte'
import './ui/win95.css'
import App from './App.svelte'
import { keepCrisp } from './lib/crisp'
import { drawScrollbars } from './lib/scrollbars'

const app = document.getElementById('app')!
keepCrisp(app)
drawScrollbars(app)
mount(App, { target: app })
