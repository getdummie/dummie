<script setup lang="ts">
import MetricsRows from '@/components/MetricsRows.vue'

const props = defineProps<{ active: boolean }>()
const ws = useInjectedAgentWorkspace()
const { latest, history, error } = useMetricsPoll(() => ws.sock.metrics(), () => ws.phase === 'open' && props.active)
</script>

<template>
  <div class="min-h-0 flex-1 overflow-y-auto">
    <p v-if="ws.phase !== 'open'" class="p-3 font-mono text-xs text-muted-foreground">
      waiting for the vm agent…
    </p>
    <p v-else-if="error && !latest" class="p-3 font-mono text-xs text-destructive" role="status">
      {{ error }}
    </p>
    <p v-else-if="!latest" class="p-3 font-mono text-xs text-muted-foreground">
      reading metrics…
    </p>
    <MetricsRows v-else :latest="latest" :history="history" :error="error" />
  </div>
</template>
