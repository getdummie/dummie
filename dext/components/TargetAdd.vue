<script setup lang="ts">
import { computed, reactive, useId } from 'vue'
import { Plus } from '@lucide/vue'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Tabs, TabsList, TabsTrigger } from '@/components/ui/tabs'
import ChoicePicker from '@/components/ChoicePicker.vue'
import type { TargetPayload } from '@/lib/network'
import {
  applyPreset,
  blankTarget,
  describeTarget,
  destinationPlaceholder,
  domainPortChoices,
  portPresets,
  presetWarning,
  resetForKind,
  toTargetPayload,
} from '@/lib/targets'

const props = defineProps<{ submit: (p: TargetPayload) => Promise<boolean>, busy: boolean }>()
const uid = useId()
const form = reactive(blankTarget())

const presets = portPresets.map(p => ({ value: p.key, label: p.label }))
const allTransports = [
  { value: 'tcp', label: 'tcp' },
  { value: 'udp', label: 'udp' },
  { value: 'icmp', label: 'icmp (ping)' },
  { value: 'any', label: 'any' },
]
const transports = computed(() => form.kind === 'host' ? allTransports.filter(t => t.value !== 'icmp') : allTransports)
const ttls = [
  { value: '0', label: 'permanently' },
  { value: '600', label: 'for 10 minutes' },
  { value: '3600', label: 'for 1 hour' },
  { value: '28800', label: 'for 8 hours' },
  { value: '86400', label: 'for 1 day' },
]

function setKind(kind: string) {
  form.kind = kind
  resetForKind(form)
}

async function add() {
  form.destination = form.destination.trim()
  if (!form.destination) return
  if (await props.submit(toTargetPayload(form))) {
    Object.assign(form, blankTarget(), { kind: form.kind, ttl_seconds: form.ttl_seconds })
  }
}
</script>

<template>
  <form class="space-y-3" @submit.prevent="add">
    <Tabs :model-value="form.kind" @update:model-value="setKind(String($event))">
      <TabsList class="h-8" aria-label="Destination type">
        <TabsTrigger value="domain" class="h-6 font-mono text-xs">domain</TabsTrigger>
        <TabsTrigger value="host" class="h-6 font-mono text-xs">domain:port</TabsTrigger>
        <TabsTrigger value="ip" class="h-6 font-mono text-xs">ip or cidr</TabsTrigger>
      </TabsList>
    </Tabs>

    <div>
      <label :for="`${uid}-dest`" class="sr-only">Destination</label>
      <Input :id="`${uid}-dest`" v-model="form.destination" :placeholder="destinationPlaceholder(form.kind)" class="h-8 font-mono text-xs" />
    </div>

    <div v-if="form.kind === 'domain'">
      <label :for="`${uid}-dports`" class="eyebrow mb-1 block text-muted-foreground">allow on</label>
      <ChoicePicker :id="`${uid}-dports`" v-model="form.domainPorts" :choices="domainPortChoices" />
    </div>

    <template v-else>
      <div>
        <label :for="`${uid}-preset`" class="eyebrow mb-1 block text-muted-foreground">protocol</label>
        <ChoicePicker :id="`${uid}-preset`" v-model="form.preset" :choices="presets" @picked="applyPreset(form, $event)" />
      </div>
      <div class="grid grid-cols-2 gap-2">
        <div>
          <label :for="`${uid}-transport`" class="eyebrow mb-1 block text-muted-foreground">transport</label>
          <ChoicePicker :id="`${uid}-transport`" v-model="form.transport" :choices="transports" />
        </div>
        <div v-if="form.transport !== 'icmp'">
          <label :for="`${uid}-ports`" class="eyebrow mb-1 block text-muted-foreground">ports</label>
          <Input :id="`${uid}-ports`" v-model="form.ports" placeholder="443, 8000:8100" class="h-8 font-mono text-xs" />
        </div>
      </div>
      <p v-if="presetWarning(form.preset)" class="text-xs text-muted-foreground">{{ presetWarning(form.preset) }}</p>
    </template>

    <div class="grid grid-cols-2 gap-2">
      <div>
        <label :for="`${uid}-ttl`" class="eyebrow mb-1 block text-muted-foreground">allow</label>
        <ChoicePicker :id="`${uid}-ttl`" v-model="form.ttl_seconds" :choices="ttls" />
      </div>
      <div>
        <label :for="`${uid}-note`" class="eyebrow mb-1 block text-muted-foreground">note</label>
        <Input :id="`${uid}-note`" v-model="form.note" placeholder="why" class="h-8 font-mono text-xs" />
      </div>
    </div>

    <div class="flex items-center justify-between gap-2">
      <p class="min-w-0 truncate font-mono text-[11px] text-muted-foreground">{{ describeTarget(form) }}</p>
      <Button type="submit" size="sm" class="h-7 font-mono text-xs" :disabled="busy || !form.destination.trim()">
        <Plus class="size-3.5" aria-hidden="true" />
        Allow
      </Button>
    </div>
  </form>
</template>
