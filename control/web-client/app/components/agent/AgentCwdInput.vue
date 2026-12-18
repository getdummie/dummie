<script setup lang="ts">
import { Folder } from '@lucide/vue'
import { watchDebounced } from '@vueuse/core'
import { ListboxFilter } from 'reka-ui'
import { Command, CommandGroup, CommandItem, CommandList } from '@/components/ui/command'
import { Input } from '@/components/ui/input'
import type { AgentDirEntry } from '@/composables/useAgentSocket'

const props = defineProps<{
  id: string
  placeholder?: string
  list: (path: string) => Promise<{ path: string, entries: AgentDirEntry[] }>
}>()
const model = defineModel<string>({ required: true })

const focused = ref(false)
const dirs = ref<string[]>([])
let listed: string | null = null

const split = computed(() => {
  const i = model.value.lastIndexOf('/')
  return i < 0 ? null : { parent: model.value.slice(0, i + 1), prefix: model.value.slice(i + 1) }
})

const cycle = ref<{ list: string[], i: number } | null>(null)

const options = computed(() => {
  if (cycle.value) return cycle.value.list
  if (!split.value) return []
  const { parent, prefix } = split.value
  const p = prefix.toLowerCase()
  return dirs.value
    .filter(n => n !== prefix && n.toLowerCase().startsWith(p) && (p.startsWith('.') || !n.startsWith('.')))
    .slice(0, 100)
    .map(n => parent + n)
})

async function load() {
  const parent = split.value?.parent ?? null
  if (parent === listed) return
  listed = parent
  if (!parent) {
    dirs.value = []
    return
  }
  try {
    const res = await props.list(parent)
    if (listed === parent) dirs.value = res.entries.filter(e => e.dir).map(e => e.name).sort()
  }
  catch {
    if (listed === parent) {
      dirs.value = []
      listed = null
    }
  }
}

watchDebounced(() => split.value?.parent, load, { debounce: 150 })

function onFocus() {
  focused.value = true
  void load()
}

const menu = ref<HTMLElement | null>(null)

function onTab(e: KeyboardEvent) {
  if (!focused.value || !options.value.length) return
  e.preventDefault()
  const c = cycle.value
  if (!c) {
    if (options.value.length === 1) {
      model.value = `${options.value[0]}/`
      return
    }
    cycle.value = { list: [...options.value], i: e.shiftKey ? options.value.length - 1 : 0 }
  }
  else {
    c.i = (c.i + (e.shiftKey ? -1 : 1) + c.list.length) % c.list.length
  }
  model.value = cycle.value!.list[cycle.value!.i]!
  void nextTick(() => menu.value?.querySelector('[data-cycled]')?.scrollIntoView({ block: 'nearest' }))
}

function endCycle() {
  cycle.value = null
}

function onBlur() {
  focused.value = false
  endCycle()
}

function onEnter() {
  if (!cycle.value) return
  endCycle()
  focused.value = false
}

function onInput() {
  focused.value = true
  endCycle()
}

function pick(path: string) {
  endCycle()
  model.value = path
}
</script>

<template>
  <Command class="h-auto overflow-visible bg-transparent">
    <div class="relative">
      <ListboxFilter v-model="model" as-child>
        <Input
          :id="id"
          v-model="model"
          class="font-mono text-sm"
          spellcheck="false"
          autocomplete="off"
          role="combobox"
          :aria-expanded="focused && options.length > 0"
          :placeholder="placeholder"
          @focus="onFocus"
          @blur="onBlur"
          @keydown.esc="onBlur"
          @keydown.tab="onTab"
          @keydown.enter="onEnter"
          @input="onInput"
        />
      </ListboxFilter>
      <div
        v-show="focused && options.length"
        ref="menu"
        class="absolute inset-x-0 top-full z-50 mt-1 rounded-md border bg-popover shadow-md"
        @mousedown.prevent
      >
        <CommandList class="max-h-64">
          <CommandGroup>
            <CommandItem v-for="o in options" :key="o" :value="o" :data-cycled="cycle && o === model ? '' : undefined" :class="['gap-2 font-mono text-xs', cycle && o === model && 'bg-accent text-accent-foreground']" @select="pick(o)">
              <Folder class="size-3.5" aria-hidden="true" />
              <span class="truncate">{{ o }}</span>
            </CommandItem>
          </CommandGroup>
        </CommandList>
      </div>
    </div>
  </Command>
</template>
