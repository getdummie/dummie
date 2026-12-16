import { reactive, toRaw, watch } from 'vue'
import { browser } from 'wxt/browser'

export interface Settings {
  base: string
  vmId: string
  harness: string
  models: Record<string, string>
  efforts: Record<string, string>
  // Per VM, the working directory new sessions start in.
  cwds: Record<string, string>
  autoApprove: boolean
  // Firefox container SSO opens in; empty for none.
  container: string
}

export const settings = reactive<Settings>({
  base: '',
  vmId: '',
  harness: 'pi',
  models: {},
  efforts: {},
  cwds: {},
  autoApprove: false,
  container: '',
})

export async function loadSettings() {
  const got = await browser.storage.local.get('settings')
  Object.assign(settings, got.settings ?? {})
  watch(settings, (v) => {
    void browser.storage.local.set({ settings: structuredClone(toRaw(v)) })
  }, { deep: true })
}
