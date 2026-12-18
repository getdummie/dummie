<script setup lang="ts">
import { VisArea, VisAxis, VisLine, VisXYContainer } from '@unovis/vue'
import { ChartContainer, ChartCrosshair, ChartTooltip, ChartTooltipContent, componentToString, type ChartConfig } from '@/components/ui/chart'
import { metricsPct, type LiveMetrics, type MetricsSample } from '@/composables/useMetricsPoll'

const props = defineProps<{ latest: LiveMetrics, history: MetricsSample[], windowMs: number, error?: string | null }>()

type Key = 'cpu' | 'mem' | 'load' | 'disk'
type Point = { at: number, y: number } & Record<string, string | number>

const GiB = 1024 ** 3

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

function clock(t: number | Date) {
  return new Date(t).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit', second: '2-digit' })
}

function clockShort(t: number | Date) {
  return new Date(t).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' })
}

const configs: Record<Key, ChartConfig> = {
  cpu: { cpu: { label: 'cpu', color: 'var(--chart-1)' } },
  mem: { mem: { label: 'used', color: 'var(--chart-2)' } },
  load: {
    load: { label: '1m', color: 'var(--chart-3)' },
    load5: { label: '5m', color: 'var(--muted-foreground)' },
    load15: { label: '15m', color: 'var(--muted-foreground)' },
  },
  disk: { disk: { label: 'free', color: 'var(--chart-5)' } },
}

const tooltips = Object.fromEntries((Object.keys(configs) as Key[]).map(k =>
  [k, componentToString(configs[k], ChartTooltipContent, { labelFormatter: clock })],
)) as Record<Key, ReturnType<typeof componentToString>>

const charts = computed(() => {
  const m = props.latest
  const h = props.history
  const loadMax = Math.max(m.cpu_count, ...h.map(s => Math.max(s.load, s.load5, s.load15)))
  const list: {
    key: Key
    label: string
    value: string
    detail: string
    color: string
    domain: [number, number]
    unit: (v: number) => string
    data: Point[]
  }[] = [
    {
      key: 'cpu',
      label: 'cpu',
      value: `${m.cpu_percent.toFixed(0)}%`,
      detail: `${m.cpu_count} ${m.cpu_count === 1 ? 'core' : 'cores'}`,
      color: 'var(--chart-1)',
      domain: [0, 100],
      unit: v => `${v}%`,
      data: h.map(s => ({ at: s.at, y: s.cpu, cpu: `${s.cpu.toFixed(1)}%` })),
    },
    {
      key: 'mem',
      label: 'memory',
      value: `${metricsPct(m.mem_used, m.mem_total).toFixed(0)}%`,
      detail: `${bytes(m.mem_used)} / ${bytes(m.mem_total)}`,
      color: 'var(--chart-2)',
      domain: [0, 100],
      unit: v => `${v}%`,
      data: h.map(s => ({ at: s.at, y: s.mem, mem: `${s.mem.toFixed(1)}%` })),
    },
    {
      key: 'load',
      label: 'load',
      value: m.load1.toFixed(2),
      detail: `${m.load5.toFixed(2)} ${m.load15.toFixed(2)}`,
      color: 'var(--chart-3)',
      domain: [0, Math.ceil(loadMax)],
      unit: v => `${v}`,
      data: h.map(s => ({
        at: s.at,
        y: s.load,
        load: s.load.toFixed(2),
        load5: s.load5.toFixed(2),
        load15: s.load15.toFixed(2),
      })),
    },
    {
      key: 'disk',
      label: 'disk free',
      value: bytes(m.disk_free),
      detail: `of ${bytes(m.disk_total)}`,
      color: 'var(--chart-5)',
      domain: [0, Math.max(m.disk_total / GiB, 1)],
      unit: v => `${Math.round(v)} GiB`,
      data: h.map(s => ({ at: s.at, y: s.diskFree / GiB, disk: bytes(s.diskFree) })),
    },
  ]
  return list
})

const xDomain = computed<[number, number]>(() => {
  const end = props.history.at(-1)?.at ?? Date.now()
  return [end - props.windowMs, end]
})

const x = (d: Point) => d.at
const y = (d: Point) => d.y
</script>

<template>
  <div>
    <div class="grid gap-3 sm:grid-cols-2">
      <div v-for="c in charts" :key="c.key" class="min-w-0 rounded-md border border-border p-3">
        <div class="flex items-baseline gap-2 font-mono">
          <span class="flex shrink-0 items-center gap-1.5 text-xs text-muted-foreground">
            <span class="size-1.5 rounded-full" :style="{ backgroundColor: c.color }" aria-hidden="true" />
            {{ c.label }}
          </span>
          <span class="min-w-0 truncate text-[11px] text-muted-foreground/70 tabular-nums">{{ c.detail }}</span>
          <span class="ml-auto shrink-0 text-sm font-medium tabular-nums">{{ c.value }}</span>
        </div>
        <ChartContainer :config="configs[c.key]" class="mt-2 aspect-auto h-32" cursor>
          <VisXYContainer
            :data="c.data"
            :x-domain="xDomain"
            :y-domain="c.domain"
            :margin="{ left: 4, right: 4 }"
          >
            <VisArea :x="x" :y="y" :color="c.color" :opacity="0.15" />
            <VisLine :x="x" :y="y" :color="c.color" :line-width="1.5" />
            <VisAxis
              type="x"
              :num-ticks="4"
              :tick-format="clockShort"
              :tick-line="false"
              :domain-line="false"
              :grid-line="false"
            />
            <VisAxis
              type="y"
              :num-ticks="3"
              :tick-format="c.unit"
              :tick-line="false"
              :domain-line="false"
            />
            <ChartTooltip />
            <ChartCrosshair :template="tooltips[c.key]" :color="c.color" />
          </VisXYContainer>
        </ChartContainer>
      </div>
    </div>
    <p class="mt-2 flex items-center gap-1.5 font-mono text-[11px] text-muted-foreground/70">
      <span class="size-1.5 animate-pulse rounded-full bg-emerald-500" aria-hidden="true" />
      up {{ duration(latest.uptime) }}
      <span v-if="error" class="truncate text-destructive">· {{ error }}</span>
    </p>
  </div>
</template>
