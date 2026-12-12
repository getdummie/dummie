<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { LoaderCircle } from '@lucide/vue'
import ChatView from '@/components/ChatView.vue'
import SetupUrl from '@/components/SetupUrl.vue'
import SignIn from '@/components/SignIn.vue'
import { refresh, signout, type AuthUser } from '@/lib/api'
import { settings } from '@/lib/settings'

const user = ref<AuthUser | null>(null)
const ready = ref(false)

async function check() {
  ready.value = false
  user.value = settings.base ? await refresh() : null
  ready.value = true
}

async function signOut() {
  await signout()
  user.value = null
}

function changeServer() {
  settings.base = ''
  settings.vmId = ''
  user.value = null
}

onMounted(check)
</script>

<template>
  <main class="flex h-full min-h-0 flex-col">
    <div v-if="!ready" class="flex flex-1 items-center justify-center gap-2 font-mono text-xs text-muted-foreground" role="status">
      <LoaderCircle class="size-3.5 animate-spin" aria-hidden="true" />
      connecting
    </div>
    <SetupUrl v-else-if="!settings.base" @done="check" />
    <SignIn v-else-if="!user" @signed-in="user = $event" @change-server="changeServer" />
    <ChatView v-else :user="user" @sign-out="signOut" @change-server="changeServer" @expired="user = null" />
  </main>
</template>
