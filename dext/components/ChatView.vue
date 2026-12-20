<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref, useId, watch } from 'vue'
import { CircleCheck, ExternalLink, FolderPlus, Plus, RotateCw, Shield } from '@lucide/vue'
import { browser } from 'wxt/browser'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Tabs, TabsList, TabsTrigger } from '@/components/ui/tabs'
import AgentComposer from '@/components/AgentComposer.vue'
import ApprovalCards from '@/components/ApprovalCards.vue'
import AgentThread from '@/components/AgentThread.vue'
import HarnessIcon from '@/components/HarnessIcon.vue'
import NetworkView from '@/components/NetworkView.vue'
import SessionPicker from '@/components/SessionPicker.vue'
import SettingsMenu from '@/components/SettingsMenu.vue'
import VmPicker from '@/components/VmPicker.vue'
import type { AuthUser } from '@/lib/api'
import { settings } from '@/lib/settings'
import { useChat } from '@/lib/useChat'

defineProps<{ user: AuthUser }>()
const emit = defineEmits<{ signOut: [], changeServer: [], expired: [] }>()
const uid = useId()
const c = useChat()
const view = ref<'chat' | 'network'>('chat')

const status = {
  idle: { dot: 'bg-muted-foreground/40', label: 'no vm' },
  connecting: { dot: 'bg-chart-3 animate-pulse', label: 'connecting' },
  open: { dot: 'bg-primary', label: 'connected' },
  closed: { dot: 'bg-chart-3 animate-pulse', label: 'reconnecting' },
  error: { dot: 'bg-destructive', label: 'error' },
}

watch(() => settings.vmId, id => c.connect(id))
watch(c.error, (e) => {
  if (e && /session has ended/.test(e)) emit('expired')
})
onMounted(() => c.connect(settings.vmId))

function openVm() {
  void browser.tabs.create({ url: `${settings.base}/vms/${encodeURIComponent(settings.vmId)}` })
}
onBeforeUnmount(() => c.close())
</script>

<template>
  <header class="flex items-center gap-1 border-b px-2 py-2">
    <VmPicker v-model="settings.vmId" @expired="emit('expired')" />
    <span
      class="mx-1 size-2 shrink-0 rounded-full"
      :class="status[c.phase.value].dot"
      :title="status[c.phase.value].label"
      role="status"
      :aria-label="status[c.phase.value].label"
    />
    <Button
      variant="ghost"
      size="icon"
      class="size-8 shrink-0"
      :disabled="!settings.vmId"
      aria-label="Open the VM page"
      title="Open the VM page"
      @click="openVm"
    >
      <ExternalLink class="size-4" aria-hidden="true" />
    </Button>
    <Button
      :variant="view === 'network' ? 'secondary' : 'ghost'"
      size="icon"
      class="size-8 shrink-0"
      :disabled="!settings.vmId"
      :aria-pressed="view === 'network'"
      aria-label="Allowed and denied destinations"
      title="Allowed and denied destinations"
      @click="view = view === 'network' ? 'chat' : 'network'"
    >
      <Shield class="size-4" aria-hidden="true" />
    </Button>
    <SessionPicker :sessions="c.sessions.value" :active="c.activeKey.value" :disabled="c.phase.value !== 'open'" @open="c.openSession" />
    <Button
      variant="ghost"
      size="icon"
      class="size-8 shrink-0"
      :disabled="c.phase.value !== 'open' || !c.activeKey.value"
      aria-label="New session"
      title="New session"
      @click="c.startNew"
    >
      <Plus class="size-4" aria-hidden="true" />
    </Button>
    <SettingsMenu :user="user" @sign-out="emit('signOut')" @change-server="emit('changeServer')" />
  </header>

  <div v-if="c.activeKey.value && view === 'chat'" class="flex items-center gap-2 border-b px-3 py-1.5 font-mono text-xs text-muted-foreground">
    <HarnessIcon :harness="c.harness.value" />
    <span class="truncate">{{ c.title.value }}</span>
  </div>

  <div v-if="!settings.vmId" class="flex flex-1 flex-col items-center justify-center gap-2 px-6 text-center">
    <p class="text-sm">Pick a VM to talk to its agent.</p>
    <p class="text-xs text-muted-foreground">The agent runs on the VM and can read or act on the page you're looking at.</p>
  </div>

  <template v-else-if="view === 'network'">
    <NetworkView :vm-id="settings.vmId" @expired="emit('expired')" />
    <ApprovalCards :approvals="c.approvals.value" />
  </template>

  <div v-else-if="c.phase.value === 'error'" class="flex flex-1 flex-col items-center justify-center gap-3 px-6 text-center">
    <p class="font-mono text-xs text-destructive" role="alert">{{ c.error.value }}</p>
    <Button variant="outline" size="sm" class="font-mono text-xs" @click="c.connect(settings.vmId)">
      <RotateCw class="size-3.5" aria-hidden="true" />
      Retry
    </Button>
  </div>

  <template v-else>
    <div v-if="!c.activeKey.value" class="flex-1 overflow-y-auto px-3 py-6">
      <p :id="`${uid}-harness`" class="eyebrow mb-2 text-muted-foreground">agent</p>
      <Tabs :model-value="c.harness.value" class="mb-6" @update:model-value="c.pickHarness(String($event))">
        <TabsList class="h-auto flex-wrap justify-start" :aria-labelledby="`${uid}-harness`">
          <TabsTrigger
            v-for="h in c.hello.value?.harnesses ?? []"
            :key="h.name"
            :value="h.name"
            class="h-7 flex-none gap-1.5 font-mono text-xs"
            :class="!h.available && 'opacity-60'"
          >
            <HarnessIcon :harness="h.name" />
            {{ h.name }}
          </TabsTrigger>
        </TabsList>
      </Tabs>
      <p v-if="c.harnessInfo.value && !c.harnessInfo.value.available" class="mb-6 font-mono text-xs text-destructive">
        {{ c.harnessInfo.value.error }}
      </p>

      <label :for="`${uid}-cwd`" class="eyebrow mb-2 block text-muted-foreground">working directory</label>
      <Input :id="`${uid}-cwd`" v-model="c.newCwd.value" placeholder="~/app" class="font-mono text-xs" />
      <div class="mt-2 flex min-h-7 flex-wrap items-center gap-2 font-mono text-xs" role="status">
        <span v-if="c.cwdState.value === 'dir'" class="inline-flex items-center gap-1 text-muted-foreground">
          <CircleCheck class="size-3.5 text-primary-text" aria-hidden="true" />
          exists
        </span>
        <span v-else-if="c.cwdState.value === 'file'" class="text-destructive">that is a file, not a directory</span>
        <template v-else-if="c.cwdState.value === 'missing'">
          <span class="text-muted-foreground">does not exist yet</span>
          <Button variant="outline" size="sm" class="h-7 font-mono text-xs" @click="c.createCwd">
            <FolderPlus class="size-3.5" aria-hidden="true" />
            Create it
          </Button>
        </template>
      </div>
      <p class="mt-1 text-xs text-muted-foreground">
        A new {{ c.harness.value }} session starts here with your first message. The page you're on goes with every message.
      </p>
      <p v-if="c.hello.value && !c.hello.value.browser_tools" class="mt-4 font-mono text-xs text-destructive">
        This VM's dinit predates browser tools: the agent sees the page's url and title only. Run dinit upgrade in the VM.
      </p>
    </div>

    <AgentThread v-else :chat="c.chat.value" />

    <ApprovalCards :approvals="c.approvals.value" />

    <p v-if="c.actionError.value" class="w-full px-3 pb-2 font-mono text-xs text-destructive" role="alert">
      {{ c.actionError.value }}
    </p>
    <p v-if="c.chat.value.busy" class="px-3 pb-1 font-mono text-xs text-muted-foreground">{{ c.busyHint.value }}</p>
    <AgentComposer
      :busy="c.chat.value.busy"
      :sending="c.sending.value"
      :disabled="c.phase.value !== 'open' || !c.harnessInfo.value?.available"
      :models="c.models.value"
      :model="c.model.value"
      :efforts="c.efforts.value"
      :effort="c.effort.value"
      @send="c.send"
      @stop="c.stop"
      @model="c.setModel"
      @effort="c.setEffort"
    />
  </template>
</template>
