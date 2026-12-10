import { ref } from 'vue'
import { useSessionStorage } from '@vueuse/core'

const open = useSessionStorage('dummie:assistant-open', false)
const conversationId = useSessionStorage<string | null>('dummie:assistant-conversation', null)
const enabled = ref<boolean | null>(null)

export function useAssistant() {
  const { authFetch } = useAuth()

  async function refresh() {
    try {
      const res = await authFetch('/assistant')
      enabled.value = res.ok && (await res.json()).enabled === true
    }
    catch {
      enabled.value = false
    }
    if (!enabled.value) open.value = false
  }

  function toggle() {
    open.value = !open.value
  }

  return { open, enabled, conversationId, refresh, toggle }
}
