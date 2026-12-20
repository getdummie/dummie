import { onBeforeUnmount, onMounted, ref, watch, type Ref } from 'vue'
import { browser } from 'wxt/browser'
import { ApiError, authFetch, message } from '@/lib/api'
import {
  deniedKey,
  groupEntriesAsTargets,
  tempAllowPayload,
  type DeniedAttempt,
  type TargetRecord,
  type VmGroup,
} from '@/lib/targets'

const deniedWindowSeconds = 3600

export interface TargetPayload {
  kind: string
  destination: string
  transport: string
  ports: string
  note: string
  ttl_seconds: number
}

async function check(res: Response, fallback: string) {
  if (res.ok) return
  throw new ApiError((await message(res)) || fallback, res.status)
}

function tabHost(url?: string) {
  if (!url || !/^https?:/.test(url)) return ''
  try {
    return new URL(url).hostname
  }
  catch {
    return ''
  }
}

export function useNetwork(vmId: Ref<string>, onExpired: () => void) {
  const items = ref<TargetRecord[]>([])
  const groups = ref<VmGroup[]>([])
  const groupTargets = ref<TargetRecord[]>([])
  const denied = ref<DeniedAttempt[]>([])
  const deniedAvailable = ref(true)
  const loaded = ref(false)
  const refreshing = ref(false)
  const busy = ref<string | null>(null)
  const error = ref<string | null>(null)
  const site = ref('')

  async function guard(key: string, fn: () => Promise<void>) {
    busy.value = key
    error.value = null
    try {
      await fn()
      return true
    }
    catch (e) {
      if (e instanceof ApiError && e.status === 401) onExpired()
      error.value = e instanceof Error ? e.message : 'Something went wrong'
      return false
    }
    finally {
      busy.value = null
    }
  }

  async function loadTargets() {
    const res = await authFetch(`/vms/${vmId.value}/targets`)
    await check(res, 'Could not list allowed destinations')
    const data = await res.json()
    items.value = data.items ?? []
    groups.value = data.groups ?? []
    groupTargets.value = groupEntriesAsTargets(groups.value)
  }

  async function loadDenied() {
    try {
      const res = await authFetch(`/vms/${vmId.value}/denied?seconds=${deniedWindowSeconds}`)
      await check(res, 'Could not list denied attempts')
      const data = await res.json()
      denied.value = data.items ?? []
      deniedAvailable.value = data.available ?? false
    }
    catch (e) {
      if (e instanceof ApiError && e.status === 401) throw e
      deniedAvailable.value = false
    }
  }

  async function refresh() {
    if (!vmId.value || refreshing.value) return
    refreshing.value = true
    error.value = null
    try {
      await Promise.all([loadTargets(), loadDenied()])
    }
    catch (e) {
      if (e instanceof ApiError && e.status === 401) onExpired()
      error.value = e instanceof Error ? e.message : 'Could not load the network lists'
    }
    finally {
      refreshing.value = false
      loaded.value = true
    }
  }

  async function create(payload: TargetPayload, key: string) {
    return guard(key, async () => {
      const res = await authFetch(`/vms/${vmId.value}/targets`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(payload),
      })
      if (res.status !== 409) await check(res, `Could not allow ${payload.destination}`)
      await loadTargets()
    })
  }

  const allow = (d: DeniedAttempt, ttl?: number) => create(tempAllowPayload(d, ttl), deniedKey(d))

  const allowSite = (ttl: number) => create({
    kind: 'domain',
    destination: site.value,
    transport: 'tcp',
    ports: '80,443',
    note: 'allowed from the browser extension',
    ttl_seconds: ttl,
  }, 'site')

  async function remove(t: TargetRecord) {
    return guard(t.id, async () => {
      const res = await authFetch(`/vms/${vmId.value}/targets/${t.id}`, { method: 'DELETE' })
      if (res.status !== 404) await check(res, `Could not remove ${t.destination}`)
      await loadTargets()
    })
  }

  async function readSite() {
    const [tab] = await browser.tabs.query({ active: true, lastFocusedWindow: true })
    site.value = tabHost(tab?.url)
  }
  const onActivated = () => void readSite()
  const onUpdated = (_id: number, change: { url?: string }, tab: { active?: boolean }) => {
    if (change.url && tab.active) void readSite()
  }

  watch(vmId, () => {
    items.value = []
    groups.value = []
    groupTargets.value = []
    denied.value = []
    loaded.value = false
    void refresh()
  })

  onMounted(() => {
    browser.tabs.onActivated.addListener(onActivated)
    browser.tabs.onUpdated.addListener(onUpdated)
    void readSite()
    void refresh()
  })
  onBeforeUnmount(() => {
    browser.tabs.onActivated.removeListener(onActivated)
    browser.tabs.onUpdated.removeListener(onUpdated)
  })

  return {
    items, groups, groupTargets, denied, deniedAvailable, loaded, refreshing, busy, error, site,
    refresh, create, allow, allowSite, remove,
  }
}
