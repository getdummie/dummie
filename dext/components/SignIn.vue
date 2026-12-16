<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref, useId } from 'vue'
import { browser } from 'wxt/browser'
import ContainerPicker from '@/components/ContainerPicker.vue'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { oidcProviders, oidcStartURL, refresh, signin, type AuthUser, type OIDCProvider } from '@/lib/api'
import { adoptSession, containerSession, listContainers, type Container } from '@/lib/containers'
import { settings } from '@/lib/settings'

const emit = defineEmits<{ signedIn: [user: AuthUser], changeServer: [] }>()
const uid = useId()

const identifier = ref('')
const password = ref('')
const busy = ref(false)
const error = ref<string | null>(null)
const providers = ref<OIDCProvider[]>([])
const containers = ref<Container[]>([])
const waiting = ref<string | null>(null)
let cancelled = false

onMounted(async () => {
  [providers.value, containers.value] = await Promise.all([oidcProviders(), listContainers()])
})
onBeforeUnmount(() => {
  cancelled = true
})

async function submit() {
  error.value = null
  busy.value = true
  try {
    emit('signedIn', await signin(identifier.value.trim(), password.value))
  }
  catch (e) {
    error.value = e instanceof Error ? e.message : 'Could not sign in'
  }
  finally {
    busy.value = false
  }
}

// The provider signs the user in to dummie in a tab; the session cookie it
// leaves is the extension's too, so this waits for a refresh to succeed.
async function sso(p: OIDCProvider) {
  error.value = null
  waiting.value = p.slug
  const store = containers.value.find(c => c.cookieStoreId === settings.container)?.cookieStoreId
  try {
    const previous = store ? (await containerSession(store))?.value : undefined
    const tab = await browser.tabs.create({ url: oidcStartURL(p.slug), ...(store && { cookieStoreId: store }) })
    const until = Date.now() + 5 * 60_000
    while (!cancelled && Date.now() < until) {
      await new Promise(r => setTimeout(r, 2000))
      const user = !store || await adoptSession(store, previous) ? await refresh() : null
      if (user) {
        if (tab.id) await browser.tabs.remove(tab.id).catch(() => {})
        emit('signedIn', user)
        return
      }
      if (tab.id && !(await browser.tabs.get(tab.id).catch(() => null))) {
        error.value = 'The sign-in tab was closed before signing in'
        return
      }
    }
    if (!cancelled) error.value = 'Sign-in timed out'
  }
  catch (e) {
    error.value = e instanceof Error ? e.message : 'Could not open the sign-in tab'
  }
  finally {
    waiting.value = null
  }
}
</script>

<template>
  <div class="mx-auto flex w-full max-w-sm flex-1 flex-col justify-center gap-6 px-6">
    <div>
      <p class="eyebrow text-muted-foreground">dummie</p>
      <h1 class="mt-2 text-lg font-semibold">Sign in</h1>
      <p class="mt-1 truncate font-mono text-xs text-muted-foreground" :title="settings.base">{{ settings.base }}</p>
    </div>

    <div v-if="providers.length" class="space-y-3">
      <Button
        v-for="p in providers"
        :key="p.slug"
        type="button"
        variant="secondary"
        class="w-full font-mono text-sm"
        :disabled="!!waiting"
        @click="sso(p)"
      >
        {{ waiting === p.slug ? 'Finish signing in in the new tab…' : `Continue with ${p.display_name}` }}
      </Button>
      <ContainerPicker v-if="containers.length" v-model="settings.container" :containers="containers" :disabled="!!waiting" />
      <div class="flex items-center gap-3" aria-hidden="true">
        <span class="h-px flex-1 bg-border" />
        <span class="eyebrow text-muted-foreground">or</span>
        <span class="h-px flex-1 bg-border" />
      </div>
    </div>

    <form class="space-y-4" @submit.prevent="submit">
      <div class="space-y-2">
        <Label :for="`${uid}-id`">Username or email</Label>
        <Input :id="`${uid}-id`" v-model="identifier" autocomplete="username" required />
      </div>
      <div class="space-y-2">
        <Label :for="`${uid}-pw`">Password</Label>
        <Input :id="`${uid}-pw`" v-model="password" type="password" autocomplete="current-password" required />
      </div>
      <p v-if="error" class="font-mono text-xs text-destructive" role="alert">{{ error }}</p>
      <Button type="submit" class="w-full" :disabled="busy || !!waiting">
        {{ busy ? 'Signing in…' : 'Sign in' }}
      </Button>
    </form>

    <Button variant="link" size="sm" class="self-center font-mono text-xs text-muted-foreground" @click="emit('changeServer')">
      Use a different dummie
    </Button>
  </div>
</template>
