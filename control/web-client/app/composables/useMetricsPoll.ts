export interface LiveMetrics {
  cpu_count: number
  cpu_percent: number
  load1: number
  load5: number
  load15: number
  mem_total: number
  mem_used: number
  disk_total: number
  disk_free: number
  uptime: number
}

export interface MetricsSample {
  at: number
  cpu: number
  mem: number
  load: number
  load5: number
  load15: number
  disk: number
  diskFree: number
}

export const METRICS_KEEP = 60

export function metricsPct(part: number, whole: number) {
  return whole > 0 ? (part / whole) * 100 : 0
}

// Polls read every interval while enabled is true, keeping the last keep
// readings for the sparklines and graphs.
export function useMetricsPoll(read: () => Promise<LiveMetrics>, enabled: () => boolean, { interval = 2000, keep = METRICS_KEEP } = {}) {
  const latest = shallowRef<LiveMetrics | null>(null)
  const history = shallowRef<MetricsSample[]>([])
  const error = ref<string | null>(null)
  let timer: ReturnType<typeof setTimeout> | null = null
  let stopped = false

  async function poll() {
    timer = null
    if (stopped) return
    if (enabled()) {
      try {
        const m = await read()
        latest.value = m
        error.value = null
        history.value = [...history.value, {
          at: Date.now(),
          cpu: m.cpu_percent,
          mem: metricsPct(m.mem_used, m.mem_total),
          load: m.load1,
          load5: m.load5,
          load15: m.load15,
          disk: metricsPct(m.disk_total - m.disk_free, m.disk_total),
          diskFree: m.disk_free,
        }].slice(-keep)
        // The first cpu reading has nothing to compare against, so a second
        // comes right after it.
        if (history.value.length === 1 && !stopped) {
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

  return { latest, history, error }
}
