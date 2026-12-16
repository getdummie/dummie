import { createApp } from 'vue'
import '@/assets/main.css'
import App from './App.vue'
import { loadSettings } from '@/lib/settings'
import { applyTheme } from '@/lib/theme'

applyTheme()

void loadSettings().then(() => createApp(App).mount('#app'))
