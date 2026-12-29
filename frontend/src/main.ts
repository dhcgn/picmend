import { mount } from 'svelte'
import '@fontsource-variable/instrument-sans/standard.css'
import './app.css'
import App from './App.svelte'

// The Wails runtime handles files dropped on the window. A plain browser does not need it.
if (location.hostname.endsWith('wails.localhost') || location.protocol === 'wails:') {
  void import('@wailsio/runtime')
}

mount(App, { target: document.getElementById('app')! })
