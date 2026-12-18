<script setup lang="ts">
import type { AgentMetrics } from '@/composables/useAgentSocket'

const props = defineProps<{ active: boolean }>()
const ws = useInjectedAgentWorkspace()

const interval = 2000
const keep = 60

const latest = shallowRef<AgentMetrics | null>(null)
const history = shallowRef<{ cpu: number, mem: number, load: number, disk: number }[]>([])
const error = ref<string | null>(null)
let timer: ReturnType<typeof setTimeout> | null = null
let stopped = false

async function poll() {
  timer = null
  if (stopped) return
  if (ws.phase === 'open' && props.active) {
    try {
      const m = await ws.sock.metrics()
      latest.value = m
      error.value = null
      history.value = [...history.value, {
        cpu: m.cpu_percent,
        mem: pct(m.mem_used, m.mem_total),
        load: m.load1,
        disk: pct(m.disk_total - m.disk_free, m.disk_total),
      }].slice(-keep)
      if (history.value.length === 1) {
        timer = setTimeout(poll, 500)
        return
      }
    }
    catch (e) {
      error.value = e instanceof Error ? e.message : 'could not read metrics'
    }
  }
  if (!stopped) timer = setTimeout(poll, interval)
}

onMounted(poll)
onBeforeUnmount(() => {
  stopped = true
  if (timer) clearTimeout(timer)
})

function pct(part: number, whole: number) {
  return whole > 0 ? (part / whole) * 100 : 0
}

function bytes(n: number) {
  const units = ['B', 'KiB', 'MiB', 'GiB', 'TiB']
  let i = 0
  while (n >= 1024 && i < units.length - 1) {
    n /= 1024
    i++
  }
  return `${n.toFixed(i === 0 ? 0 : 1)} ${units[i]}`
}

function duration(s: number) {
  const d = Math.floor(s / 86400)
  const h = Math.floor((s % 86400) / 3600)
  const m = Math.floor((s % 3600) / 60)
  return d ? `${d}d ${h}h` : h ? `${h}h ${m}m` : `${m}m`
}

type Key = 'cpu' | 'mem' | 'load' | 'disk'
type Level = 'ok' | 'warn' | 'bad'

function level(v: number, warn: number, bad: number): Level {
  return v >= bad ? 'bad' : v >= warn ? 'warn' : 'ok'
}

const rows = computed(() => {
  const m = latest.value
  if (!m) return []
  const mem = pct(m.mem_used, m.mem_total)
  const diskUsed = pct(m.disk_total - m.disk_free, m.disk_total)
  const load = m.load1 / Math.max(m.cpu_count, 1)
  return [
    {
      key: 'cpu' as Key,
      label: 'cpu',
      value: `${m.cpu_percent.toFixed(0)}%`,
      detail: `${m.cpu_count} ${m.cpu_count === 1 ? 'core' : 'cores'}`,
      max: 100,
      color: 'text-chart-1',
      level: level(m.cpu_percent, 75, 90),
    },
    {
      key: 'mem' as Key,
      label: 'mem',
      value: `${mem.toFixed(0)}%`,
      detail: `${bytes(m.mem_used)} / ${bytes(m.mem_total)}`,
      max: 100,
      color: 'text-chart-2',
      level: level(mem, 80, 92),
    },
    {
      key: 'load' as Key,
      label: 'load',
      value: m.load1.toFixed(2),
      rest: [m.load5.toFixed(2), m.load15.toFixed(2)],
      max: Math.max(m.cpu_count, ...history.value.map(h => h.load)),
      color: 'text-chart-3',
      level: level(load, 1, 2),
    },
    {
      key: 'disk' as Key,
      label: 'disk',
      value: bytes(m.disk_free),
      detail: `free of ${bytes(m.disk_total)}`,
      max: 100,
      color: 'text-chart-5',
      level: level(diskUsed, 85, 95),
    },
  ]
})

const levelClass: Record<Level, string> = { ok: '', warn: 'text-amber-500', bad: 'text-destructive' }

function line(key: Key, max: number) {
  const h = history.value
  if (h.length < 2) return null
  const pts = h.map((s, i) => {
    const x = ((keep - h.length + i) / (keep - 1)) * 100
    const y = 23 - (Math.min(s[key], max) / (max || 1)) * 22
    return [x.toFixed(2), y.toFixed(2)]
  })
  const stroke = pts.map(p => p.join(',')).join(' ')
  return { stroke, area: `${pts[0]![0]},24 ${stroke} 100,24` }
}

const uid = useId()
</script>

<template>
  <div class="@container min-h-0 flex-1 overflow-y-auto">
    <p v-if="ws.phase !== 'open'" class="p-3 font-mono text-xs text-muted-foreground">
      waiting for the vm agent…
    </p>
    <p v-else-if="error && !latest" class="p-3 font-mono text-xs text-destructive" role="status">
      {{ error }}
    </p>
    <p v-else-if="!latest" class="p-3 font-mono text-xs text-muted-foreground">
      reading metrics…
    </p>
    <template v-else>
      <div class="grid grid-cols-1 divide-y divide-border @md:grid-cols-2 @md:divide-y-0 @2xl:grid-cols-3">
        <div v-for="r in rows" :key="r.key" class="min-w-0 px-3 pt-1.5 pb-1 @[16rem]:pt-2 @[16rem]:pb-1.5 @md:border-b @md:border-border">
          <div class="flex items-baseline gap-2 font-mono">
            <span class="flex shrink-0 items-center gap-1.5 text-xs text-muted-foreground">
              <span class="size-1.5 rounded-full bg-current" :class="r.color" aria-hidden="true" />
              {{ r.label }}
            </span>
            <span v-if="r.detail" class="hidden min-w-0 truncate text-[11px] @[16rem]:inline text-muted-foreground/70 tabular-nums">
              {{ r.detail }}
            </span>
            <span class="ml-auto shrink-0 text-sm font-medium tabular-nums" :class="levelClass[r.level]">
              {{ r.value }}
              <span v-for="(v, i) in r.rest" :key="i" class="ml-1 hidden text-xs font-normal text-muted-foreground @[16rem]:inline">{{ v }}</span>
            </span>
          </div>
          <div class="truncate pl-3 font-mono text-[11px] text-muted-foreground/70 tabular-nums @[16rem]:hidden">
            {{ r.detail ?? r.rest?.join(' ') }}
          </div>
          <svg viewBox="0 0 100 24" preserveAspectRatio="none" class="mt-0.5 h-4 w-full @[16rem]:mt-1 @[16rem]:h-5" :class="r.color" aria-hidden="true">
            <defs>
              <linearGradient :id="`${uid}-${r.key}`" x1="0" y1="0" x2="0" y2="1">
                <stop offset="0" stop-color="currentColor" stop-opacity="0.25" />
                <stop offset="1" stop-color="currentColor" stop-opacity="0" />
              </linearGradient>
            </defs>
            <line x1="0" y1="23.5" x2="100" y2="23.5" class="stroke-border" stroke-width="1" vector-effect="non-scaling-stroke" />
            <template v-if="line(r.key, r.max)">
              <polygon :points="line(r.key, r.max)!.area" :fill="`url(#${uid}-${r.key})`" />
              <polyline
                :points="line(r.key, r.max)!.stroke"
                fill="none"
                stroke="currentColor"
                stroke-width="1.25"
                stroke-linejoin="round"
                vector-effect="non-scaling-stroke"
              />
            </template>
          </svg>
        </div>
      </div>
      <p class="sticky bottom-0 flex items-center gap-1.5 bg-background px-3 py-1.5 font-mono text-[11px] text-muted-foreground/70">
        <span class="size-1.5 animate-pulse rounded-full bg-emerald-500" aria-hidden="true" />
        up {{ duration(latest.uptime) }}
        <span v-if="error" class="truncate text-destructive">· {{ error }}</span>
      </p>
    </template>
  </div>
</template>
