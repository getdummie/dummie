<script setup lang="ts">
import { computed, ref, toRef } from 'vue'
import { ClockPlus, Pin, Plus, RotateCw, Trash2, X } from '@lucide/vue'
import { Button } from '@/components/ui/button'
import Hostname from '@/components/Hostname.vue'
import TargetAdd from '@/components/TargetAdd.vue'
import { useNetwork } from '@/lib/network'
import {
  deniedCovered,
  deniedKey,
  deniedParent,
  isEverywhere,
  tempAllowTTL,
  type DeniedAttempt,
  type TargetRecord,
} from '@/lib/targets'

const props = defineProps<{ vmId: string }>()
const emit = defineEmits<{ expired: [] }>()
const n = useNetwork(toRef(props, 'vmId'), () => emit('expired'))
const adding = ref(false)
const minutes = tempAllowTTL / 60

const allTargets = computed(() => [...n.items.value, ...n.groupTargets.value])
const allowAll = computed(() => allTargets.value.some(isEverywhere))

const siteAttempt = computed<DeniedAttempt>(() => ({
  kind: 'lookup', domain: n.site.value, address: '', proto: '', port: 0, app_proto: '', attempts: 0, last_seen: '', signature: '',
}))
const siteCovered = computed(() => !!n.site.value && deniedCovered(siteAttempt.value, allTargets.value))
const siteParent = computed(() => n.site.value ? deniedParent(siteAttempt.value, allTargets.value) : null)

const deniedRows = computed(() => n.denied.value.map(d => ({
  d,
  covered: deniedCovered(d, allTargets.value),
  parent: deniedParent(d, allTargets.value),
})).sort((a, b) => Number(a.covered) - Number(b.covered)))

function deniedLabel(d: DeniedAttempt) {
  return d.domain || d.address || '—'
}

function deniedDetail(d: DeniedAttempt) {
  return d.kind === 'lookup' ? 'lookup' : [d.proto, d.port].filter(Boolean).join(' ')
}

function portsLabel(t: Pick<TargetRecord, 'kind' | 'transport' | 'ports'>) {
  if (t.kind !== 'domain') return [t.transport, t.ports].filter(Boolean).join(' ') || 'any'
  return t.ports === 'none' ? 'lookup only' : (t.ports || '443, 80')
}

function expiry(at: string) {
  if (!at) return ''
  const s = Math.max(0, (new Date(at).getTime() - Date.now()) / 1000)
  if (s < 60) return 'expires in <1m'
  if (s < 3600) return `expires in ${Math.round(s / 60)}m`
  if (s < 86400) return `expires in ${Math.round(s / 3600)}h`
  return `expires in ${Math.round(s / 86400)}d`
}
</script>

<template>
  <div class="flex min-h-0 flex-1 flex-col overflow-y-auto">
    <div class="flex items-center justify-between gap-2 border-b px-3 py-1.5">
      <h2 class="font-mono text-xs text-muted-foreground">network</h2>
      <Button
        variant="ghost"
        size="icon"
        class="size-7"
        :disabled="n.refreshing.value"
        aria-label="Refresh denied and allowed destinations"
        title="Refresh"
        @click="n.refresh"
      >
        <RotateCw class="size-3.5" :class="n.refreshing.value && 'animate-spin'" aria-hidden="true" />
      </Button>
    </div>

    <p v-if="n.error.value" class="px-3 pt-2 font-mono text-xs text-destructive" role="alert">{{ n.error.value }}</p>

    <section v-if="n.site.value" aria-labelledby="net-site" class="border-b px-3 py-3">
      <h3 id="net-site" class="eyebrow text-muted-foreground">this tab</h3>
      <div class="mt-2 grid grid-cols-[minmax(0,1fr)_1.75rem_1.75rem] items-center gap-x-1">
        <Hostname :name="n.site.value" class="min-w-0 font-mono text-xs break-all" />
        <span v-if="siteCovered" class="col-span-2 text-right font-mono text-[11px] text-primary-text">
          allowed
        </span>
        <template v-else>
          <Button
            variant="ghost"
            size="icon"
            class="size-7"
            :disabled="n.busy.value === 'site'"
            :aria-label="`Allow ${n.site.value} for ${minutes} minutes`"
            :title="`Allow for ${minutes} minutes`"
            @click="n.allowSite(tempAllowTTL)"
          >
            <ClockPlus class="size-3.5" :class="n.busy.value === 'site' && 'animate-pulse'" aria-hidden="true" />
          </Button>
          <Button
            variant="ghost"
            size="icon"
            class="size-7"
            :disabled="n.busy.value === 'site'"
            :aria-label="`Allow ${n.site.value} permanently`"
            title="Allow permanently"
            @click="n.allowSite(0)"
          >
            <Pin class="size-3.5" :class="n.busy.value === 'site' && 'animate-pulse'" aria-hidden="true" />
          </Button>
        </template>
      </div>
      <p v-if="siteParent" class="mt-0.5 font-mono text-[11px] text-muted-foreground">
        via <span class="font-semibold">{{ siteParent }}</span>
      </p>
    </section>

    <section aria-labelledby="net-denied" class="border-b px-3 py-3">
      <div class="flex items-center justify-between gap-2">
        <h3 id="net-denied" class="eyebrow text-muted-foreground">denied</h3>
        <span class="font-mono text-[11px] text-muted-foreground">last hour</span>
      </div>
      <p v-if="!n.loaded.value" class="mt-2 text-xs text-muted-foreground">Loading…</p>
      <p v-else-if="!n.deniedAvailable.value" class="mt-2 text-xs text-muted-foreground">Denied attempts are not available right now.</p>
      <p v-else-if="!n.denied.value.length" class="mt-2 text-xs text-muted-foreground">Nothing has been denied.</p>
      <ul v-else class="mt-2 space-y-1">
        <li
          v-for="row in deniedRows"
          :key="deniedKey(row.d)"
          class="-mx-2 rounded-md px-2 py-1"
          :class="row.covered && 'bg-primary/10'"
        >
          <div class="grid grid-cols-[minmax(0,1fr)_auto_1.75rem_1.75rem] items-center gap-x-1">
            <Hostname :name="deniedLabel(row.d)" class="min-w-0 font-mono text-xs break-all" />
            <span class="px-1 font-mono text-xs tabular-nums text-muted-foreground" :title="`${row.d.attempts} attempts`">{{ row.d.attempts }}</span>
            <span v-if="row.covered" class="col-span-2 h-7" aria-hidden="true" />
            <template v-else>
              <Button
                variant="ghost"
                size="icon"
                class="size-7"
                :disabled="n.busy.value === deniedKey(row.d)"
                :aria-label="`Allow ${deniedLabel(row.d)} for ${minutes} minutes`"
                :title="`Allow for ${minutes} minutes`"
                @click="n.allow(row.d)"
              >
                <ClockPlus class="size-3.5" :class="n.busy.value === deniedKey(row.d) && 'animate-pulse'" aria-hidden="true" />
              </Button>
              <Button
                variant="ghost"
                size="icon"
                class="size-7"
                :disabled="n.busy.value === deniedKey(row.d)"
                :aria-label="`Allow ${deniedLabel(row.d)} permanently`"
                title="Allow permanently"
                @click="n.allow(row.d, 0)"
              >
                <Pin class="size-3.5" :class="n.busy.value === deniedKey(row.d) && 'animate-pulse'" aria-hidden="true" />
              </Button>
            </template>
            <p class="col-span-4 font-mono text-[11px] text-muted-foreground">
              <span v-if="row.covered" class="text-primary-text">
                allowed<template v-if="row.parent"> via <span class="font-semibold">{{ row.parent }}</span></template>
              </span>
              <template v-else>{{ deniedDetail(row.d) }}</template>
            </p>
          </div>
        </li>
      </ul>
    </section>

    <section aria-labelledby="net-allowed" class="px-3 py-3">
      <div class="flex items-center justify-between gap-2">
        <h3 id="net-allowed" class="eyebrow text-muted-foreground">allowed</h3>
        <Button
          variant="ghost"
          size="icon"
          class="size-7"
          :aria-label="adding ? 'Close the add form' : 'Add a destination'"
          :title="adding ? 'Close' : 'Add a destination'"
          :aria-expanded="adding"
          @click="adding = !adding"
        >
          <X v-if="adding" class="size-3.5" aria-hidden="true" />
          <Plus v-else class="size-3.5" aria-hidden="true" />
        </Button>
      </div>

      <div v-if="adding" class="mt-2 mb-4 rounded-lg border p-3">
        <TargetAdd :submit="p => n.create(p, 'add')" :busy="n.busy.value === 'add'" />
      </div>

      <p v-if="!n.loaded.value" class="mt-2 text-xs text-muted-foreground">Loading…</p>
      <p v-else-if="allowAll" class="mt-2 text-xs text-muted-foreground">Everything is allowed.</p>
      <p v-else-if="!allTargets.length" class="mt-2 text-xs text-muted-foreground">Nothing is allowed yet.</p>

      <ul v-if="n.items.value.length" class="mt-2 space-y-1">
        <li v-for="t in n.items.value" :key="t.id" class="grid grid-cols-[minmax(0,1fr)_1.75rem] items-center gap-x-1 py-0.5">
          <Hostname :name="t.destination" class="min-w-0 font-mono text-xs break-all" />
          <Button
            variant="ghost"
            size="icon"
            class="size-7 text-muted-foreground hover:text-destructive"
            :disabled="n.busy.value === t.id"
            :aria-label="`Remove ${t.destination}`"
            title="Remove"
            @click="n.remove(t)"
          >
            <Trash2 class="size-3.5" :class="n.busy.value === t.id && 'animate-pulse'" aria-hidden="true" />
          </Button>
          <p class="col-span-2 font-mono text-[11px] text-muted-foreground">
            {{ portsLabel(t) }}<template v-if="t.expires_at"> · {{ expiry(t.expires_at) }}</template><template v-if="t.note"> · {{ t.note }}</template>
          </p>
        </li>
      </ul>

      <div v-for="g in n.groups.value" :key="g.id" class="mt-4">
        <p class="font-mono text-[11px] text-muted-foreground">
          group <span class="font-semibold">{{ g.name }}</span><template v-if="g.expires_at"> · {{ expiry(g.expires_at) }}</template>
        </p>
        <ul class="mt-1 space-y-1 border-l pl-2">
          <li v-for="(e, i) in g.entries" :key="i" class="py-0.5">
            <Hostname :name="e.destination" class="font-mono text-xs break-all" />
            <p class="font-mono text-[11px] text-muted-foreground">{{ portsLabel(e) }}</p>
          </li>
        </ul>
      </div>
    </section>
  </div>
</template>
