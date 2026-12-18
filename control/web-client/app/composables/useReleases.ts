import { computed, ref } from 'vue'

export interface Release {
  version: string
  date: string
  url: string
  changelog: string
}

interface ReleasesResponse {
  enabled: boolean
  current_version: string
  update: Release | null
  releases: Release[]
}

const DISMISSED_UPDATE_KEY = 'dummie:dismissed-update'
const SEEN_VERSION_KEY = 'dummie:last-seen-version'

const enabled = ref(false)
const currentVersion = ref('')
const update = ref<Release | null>(null)
const releases = ref<Release[]>([])
const loaded = ref(false)
const loading = ref(false)
const error = ref(false)
const dismissedVersion = ref('')
const seenVersion = ref<string | null>(null)
const open = ref(false)

function readStorage(key: string): string {
  try {
    return localStorage.getItem(key) ?? ''
  }
  catch {
    return ''
  }
}

function writeStorage(key: string, value: string) {
  try {
    localStorage.setItem(key, value)
  }
  catch {}
}

export function useReleases() {
  const { authFetch } = useAuth()

  const updatePending = computed(() => !!update.value && update.value.version !== dismissedVersion.value)
  const hasUnseen = computed(() =>
    updatePending.value
    || (!!currentVersion.value && seenVersion.value !== null && seenVersion.value !== currentVersion.value),
  )

  async function load() {
    if (loading.value) return
    loading.value = true
    error.value = false
    dismissedVersion.value = readStorage(DISMISSED_UPDATE_KEY)
    seenVersion.value = readStorage(SEEN_VERSION_KEY)
    try {
      const res = await authFetch('/releases')
      if (!res.ok) throw new Error(String(res.status))
      const data: ReleasesResponse = await res.json()
      enabled.value = data.enabled === true
      currentVersion.value = data.current_version || ''
      update.value = data.update ?? null
      releases.value = data.releases || []
      loaded.value = true
    }
    catch {
      error.value = true
    }
    finally {
      loading.value = false
    }
  }

  function show() {
    open.value = true
    if (currentVersion.value) {
      seenVersion.value = currentVersion.value
      writeStorage(SEEN_VERSION_KEY, currentVersion.value)
    }
  }

  function dismissUpdate() {
    if (!update.value) return
    dismissedVersion.value = update.value.version
    writeStorage(DISMISSED_UPDATE_KEY, update.value.version)
  }

  return {
    enabled, currentVersion, update, releases, loaded, loading, error, open,
    updatePending, hasUnseen, load, show, dismissUpdate,
  }
}
