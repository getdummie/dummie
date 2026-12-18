<script setup lang="ts">
import { Check, History, Pencil, X } from '@lucide/vue'
import { Button } from '@/components/ui/button'
import { Command, CommandEmpty, CommandGroup, CommandInput, CommandItem, CommandList } from '@/components/ui/command'
import { Input } from '@/components/ui/input'
import { Popover, PopoverContent, PopoverTrigger } from '@/components/ui/popover'
import AgentHarnessIcon from '@/components/agent/AgentHarnessIcon.vue'
import type { AgentSession } from '@/composables/useAgentSocket'

const props = defineProps<{
  sessions: AgentSession[]
  active: string | null
  home?: string
  renamable: string[]
  rename: (s: AgentSession, name: string) => Promise<void>
}>()
const emit = defineEmits<{ open: [session: AgentSession] }>()

const open = ref(false)

const groups = computed(() => [
  { key: 'working', label: 'Working', items: props.sessions.filter(s => s.streaming) },
  { key: 'open', label: 'Open', items: props.sessions.filter(s => s.live && !s.streaming) },
  { key: 'done', label: 'Done', items: props.sessions.filter(s => !s.live) },
].filter(g => g.items.length))

function label(s: AgentSession) {
  return s.name || s.title || 'new session'
}

function shortCwd(cwd: string) {
  return props.home && cwd.startsWith(props.home) ? `~${cwd.slice(props.home.length)}` : cwd
}

const rtf = new Intl.RelativeTimeFormat(undefined, { numeric: 'auto', style: 'narrow' })
function ago(ms: number) {
  const s = Math.round((ms - Date.now()) / 1000)
  if (s > -60) return 'now'
  if (s > -3600) return rtf.format(Math.round(s / 60), 'minute')
  if (s > -86400) return rtf.format(Math.round(s / 3600), 'hour')
  return rtf.format(Math.round(s / 86400), 'day')
}

function pick(s: AgentSession) {
  open.value = false
  emit('open', s)
}

const editing = ref<AgentSession | null>(null)
const draft = ref('')
const saving = ref(false)
const renameError = ref<string | null>(null)

async function startRename(s: AgentSession) {
  editing.value = s
  draft.value = s.name || s.title || ''
  renameError.value = null
  await nextTick()
  const el = document.getElementById('agent-session-rename') as HTMLInputElement | null
  el?.focus()
  el?.select()
}

async function saveRename() {
  const s = editing.value
  const name = draft.value.trim()
  if (!s || !name || saving.value) return
  saving.value = true
  renameError.value = null
  try {
    await props.rename(s, name)
    editing.value = null
  }
  catch (e) {
    renameError.value = e instanceof Error ? e.message : 'Could not rename the session'
  }
  finally {
    saving.value = false
  }
}

watch(open, (v) => {
  if (!v) editing.value = null
})
</script>

<template>
  <Popover v-model:open="open">
    <PopoverTrigger as-child>
      <Button variant="ghost" size="icon" class="size-7 shrink-0" aria-label="past sessions">
        <History class="size-4" aria-hidden="true" />
      </Button>
    </PopoverTrigger>
    <PopoverContent align="end" class="w-80 p-0">
      <form
        v-if="editing"
        class="p-3"
        @submit.prevent="saveRename"
        @keydown.esc.stop.prevent="editing = null"
      >
        <label for="agent-session-rename" class="eyebrow mb-2 block text-muted-foreground">rename session</label>
        <div class="flex items-center gap-1">
          <Input
            id="agent-session-rename"
            v-model="draft"
            class="h-8 min-w-0 font-mono text-xs"
            maxlength="120"
            :aria-invalid="!!renameError"
            :disabled="saving"
          />
          <Button type="submit" variant="ghost" size="icon" class="size-8 shrink-0" :disabled="saving || !draft.trim()" aria-label="save name">
            <Check class="size-3.5" aria-hidden="true" />
          </Button>
          <Button type="button" variant="ghost" size="icon" class="size-8 shrink-0" aria-label="cancel renaming" @click="editing = null">
            <X class="size-3.5" aria-hidden="true" />
          </Button>
        </div>
        <p v-if="renameError" class="mt-1.5 font-mono text-[11px] text-destructive" role="alert">{{ renameError }}</p>
      </form>
      <Command v-else>
        <CommandInput placeholder="Search sessions…" />
        <CommandList class="max-h-96">
          <CommandEmpty>{{ sessions.length ? 'Nothing matches that.' : 'No sessions yet.' }}</CommandEmpty>
          <CommandGroup v-for="g in groups" :key="g.key" :heading="g.label">
            <CommandItem
              v-for="s in g.items"
              :key="s.key"
              :value="s.key"
              class="group items-start gap-2.5"
              :class="s.key === active && 'bg-muted'"
              @select="pick(s)"
            >
              <span class="relative mt-0.5">
                <AgentHarnessIcon :harness="s.harness" />
                <span
                  v-if="s.streaming"
                  class="absolute -right-0.5 -bottom-0.5 size-1.5 rounded-full bg-primary ring-2 ring-popover"
                  aria-hidden="true"
                />
              </span>
              <span class="flex min-w-0 flex-1 flex-col gap-0.5">
                <span class="flex items-baseline gap-2">
                  <span class="truncate text-sm">{{ label(s) }}</span>
                  <span class="ml-auto shrink-0 font-mono text-[11px] text-muted-foreground">{{ ago(s.updated) }}</span>
                </span>
                <span class="flex items-center gap-1 font-mono text-[11px] text-muted-foreground">
                  <span class="truncate">{{ shortCwd(s.cwd) }}</span>
                  <Button
                    v-if="renamable.includes(s.harness)"
                    variant="ghost"
                    size="icon"
                    class="ml-auto size-5 shrink-0 lg:opacity-0 lg:group-hover:opacity-100 lg:group-data-[highlighted]:opacity-100"
                    :aria-label="`rename ${label(s)}`"
                    @click.stop="startRename(s)"
                    @pointerdown.stop
                  >
                    <Pencil class="size-3" aria-hidden="true" />
                  </Button>
                </span>
              </span>
            </CommandItem>
          </CommandGroup>
        </CommandList>
      </Command>
    </PopoverContent>
  </Popover>
</template>
