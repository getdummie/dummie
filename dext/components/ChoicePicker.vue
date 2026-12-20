<script setup lang="ts">
import { computed, ref } from 'vue'
import { Check, ChevronsUpDown } from '@lucide/vue'
import { Button } from '@/components/ui/button'
import { Command, CommandGroup, CommandItem, CommandList } from '@/components/ui/command'
import { Popover, PopoverContent, PopoverTrigger } from '@/components/ui/popover'

const props = defineProps<{ choices: { value: string, label: string }[], id?: string }>()
const model = defineModel<string>({ required: true })
const emit = defineEmits<{ picked: [value: string] }>()
const open = ref(false)
const current = computed(() => props.choices.find(c => c.value === model.value))

function pick(value: string) {
  open.value = false
  model.value = value
  emit('picked', value)
}
</script>

<template>
  <Popover v-model:open="open">
    <PopoverTrigger as-child>
      <Button
        :id="id"
        variant="outline"
        size="sm"
        role="combobox"
        :aria-expanded="open"
        class="h-8 w-full min-w-0 justify-between px-2 font-mono text-xs font-normal"
      >
        <span class="truncate">{{ current?.label ?? model }}</span>
        <ChevronsUpDown class="size-3.5 shrink-0 opacity-60" aria-hidden="true" />
      </Button>
    </PopoverTrigger>
    <PopoverContent align="start" class="w-(--reka-popover-trigger-width) min-w-48 p-0">
      <Command>
        <CommandList class="max-h-72">
          <CommandGroup class="font-mono">
            <CommandItem v-for="c in choices" :key="c.value" :value="c.value" class="text-xs" @select="pick(c.value)">
              <span class="truncate">{{ c.label }}</span>
              <Check v-if="c.value === model" class="ml-auto size-3.5 shrink-0" aria-hidden="true" />
            </CommandItem>
          </CommandGroup>
        </CommandList>
      </Command>
    </PopoverContent>
  </Popover>
</template>
