<script setup lang="ts">
import { computed, ref } from 'vue'
import { History } from '@lucide/vue'
import { Button } from '@/components/ui/button'
import { Command, CommandEmpty, CommandGroup, CommandInput, CommandItem, CommandList } from '@/components/ui/command'
import { Popover, PopoverContent, PopoverTrigger } from '@/components/ui/popover'
import HarnessIcon from '@/components/HarnessIcon.vue'
import type { AgentSession } from '@/lib/agentSocket'

const props = defineProps<{ sessions: AgentSession[], active: string | null, disabled?: boolean }>()
const emit = defineEmits<{ open: [s: AgentSession] }>()

const open = ref(false)
const sorted = computed(() => [...props.sessions].sort((a, b) => b.updated - a.updated))

function ago(ms: number) {
  const s = Math.max(0, (Date.now() - ms) / 1000)
  if (s < 60) return 'now'
  if (s < 3600) return `${Math.floor(s / 60)}m`
  if (s < 86400) return `${Math.floor(s / 3600)}h`
  return `${Math.floor(s / 86400)}d`
}

function pick(s: AgentSession) {
  open.value = false
  emit('open', s)
}
</script>

<template>
  <Popover v-model:open="open">
    <PopoverTrigger as-child>
      <Button variant="ghost" size="icon" class="size-8 shrink-0" :disabled="disabled" aria-label="Past sessions" title="Past sessions">
        <History class="size-4" aria-hidden="true" />
      </Button>
    </PopoverTrigger>
    <PopoverContent align="end" class="w-80 max-w-[calc(100vw-1rem)] p-0">
      <Command>
        <CommandInput placeholder="Search sessions…" class="font-mono text-xs" />
        <CommandList class="max-h-96">
          <CommandEmpty class="font-mono text-xs">No session yet.</CommandEmpty>
          <CommandGroup heading="sessions" class="font-mono">
            <CommandItem
              v-for="s in sorted"
              :key="s.key"
              :value="`${s.name || s.title || s.id} ${s.cwd} ${s.harness}`"
              class="items-start gap-2 text-xs"
              :class="s.key === active && 'bg-accent'"
              @select="pick(s)"
            >
              <HarnessIcon :harness="s.harness" class="mt-0.5" />
              <span class="min-w-0 flex-1">
                <span class="block truncate">{{ s.name || s.title || 'untitled' }}</span>
                <span class="block truncate text-muted-foreground">{{ s.cwd }}</span>
              </span>
              <span class="shrink-0 text-muted-foreground">
                <span v-if="s.streaming" class="text-primary-text">working</span>
                <template v-else>{{ ago(s.updated) }}</template>
              </span>
            </CommandItem>
          </CommandGroup>
        </CommandList>
      </Command>
    </PopoverContent>
  </Popover>
</template>
