import { createApp } from 'vue'
import '@/assets/main.css'
import App from './App.vue'
import { loadSettings } from '@/lib/settings'

const dark = window.matchMedia('(prefers-color-scheme: dark)')
const theme = () => document.documentElement.classList.toggle('dark', dark.matches)
theme()
dark.addEventListener('change', theme)

void loadSettings().then(() => createApp(App).mount('#app'))
