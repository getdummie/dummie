<script setup lang="ts">
import { MousePointerClick } from '@lucide/vue'
import { Button } from '@/components/ui/button'
import { settings } from '@/lib/settings'
import type { Approval } from '@/lib/useChat'

defineProps<{ approvals: Approval[] }>()
</script>

<template>
  <section v-for="a in approvals" :key="a.call" class="mx-3 mb-2 rounded-lg border border-ring bg-accent/40 p-3" aria-live="polite">
    <p class="flex items-start gap-2 text-sm">
      <MousePointerClick class="mt-0.5 size-4 shrink-0" aria-hidden="true" />
      <span class="min-w-0 break-words">The agent wants to {{ a.summary }}</span>
    </p>
    <div class="mt-3 flex flex-wrap justify-end gap-2">
      <Button variant="ghost" size="sm" class="h-7 font-mono text-xs" @click="a.decide(false)">Deny</Button>
      <Button variant="outline" size="sm" class="h-7 font-mono text-xs" @click="settings.autoApprove = true">Always allow</Button>
      <Button size="sm" class="h-7 font-mono text-xs" @click="a.decide(true)">Allow</Button>
    </div>
  </section>
</template>
