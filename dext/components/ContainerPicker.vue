<script setup lang="ts">
import { computed, ref } from 'vue'
import { Check, ChevronsUpDown } from '@lucide/vue'
import { Button } from '@/components/ui/button'
import { Command, CommandEmpty, CommandGroup, CommandInput, CommandItem, CommandList } from '@/components/ui/command'
import { Popover, PopoverContent, PopoverTrigger } from '@/components/ui/popover'
import type { Container } from '@/lib/containers'

const props = defineProps<{ containers: Container[], disabled?: boolean }>()
const model = defineModel<string>({ required: true })

const open = ref(false)
const current = computed(() => props.containers.find(c => c.cookieStoreId === model.value))

function pick(id: string) {
  open.value = false
  model.value = id
}
</script>

<template>
  <Popover v-model:open="open">
    <PopoverTrigger as-child>
      <Button
        variant="outline"
        size="sm"
        role="combobox"
        :aria-expanded="open"
        aria-label="Container to sign in with"
        class="h-8 w-full justify-between px-2 font-mono text-xs"
        :disabled="disabled"
      >
        <span class="flex min-w-0 items-center gap-2">
          <span v-if="current" class="size-2 shrink-0 rounded-full" :style="{ backgroundColor: current.colorCode }" aria-hidden="true" />
          <span class="truncate">{{ current ? `Open in ${current.name}` : 'Open in no container' }}</span>
        </span>
        <ChevronsUpDown class="size-3.5 shrink-0 opacity-60" aria-hidden="true" />
      </Button>
    </PopoverTrigger>
    <PopoverContent align="start" class="w-(--reka-popover-trigger-width) p-0">
      <Command>
        <CommandInput placeholder="Search containers…" class="font-mono text-xs" />
        <CommandList class="max-h-80">
          <CommandEmpty class="font-mono text-xs">No container found.</CommandEmpty>
          <CommandGroup class="font-mono">
            <CommandItem value="none" class="text-xs" @select="pick('')">
              No container
              <Check v-if="!current" class="ml-auto size-3.5 shrink-0" aria-hidden="true" />
            </CommandItem>
            <CommandItem v-for="c in containers" :key="c.cookieStoreId" :value="c.cookieStoreId" class="text-xs" @select="pick(c.cookieStoreId)">
              <span class="size-2 shrink-0 rounded-full" :style="{ backgroundColor: c.colorCode }" aria-hidden="true" />
              <span class="truncate">{{ c.name }}</span>
              <Check v-if="c.cookieStoreId === model" class="ml-auto size-3.5 shrink-0" aria-hidden="true" />
            </CommandItem>
          </CommandGroup>
        </CommandList>
      </Command>
    </PopoverContent>
  </Popover>
</template>
