import { mount } from 'svelte'
import './ui/win95.css'
import App from './App.svelte'
import { keepCrisp } from './lib/crisp'

const app = document.getElementById('app')!
keepCrisp(app)
mount(App, { target: app })
