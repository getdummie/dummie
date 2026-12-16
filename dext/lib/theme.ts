import { watchEffect } from 'vue'
import { usePreferredDark } from '@vueuse/core'
import { settings } from '@/lib/settings'

export function applyTheme() {
  const systemDark = usePreferredDark()
  watchEffect(() => {
    const dark = settings.theme === 'system' ? systemDark.value : settings.theme === 'dark'
    document.documentElement.classList.toggle('dark', dark)
  }, { flush: 'sync' })
}
