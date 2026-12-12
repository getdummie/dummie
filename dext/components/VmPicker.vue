<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { Check, ChevronsUpDown, RotateCw } from '@lucide/vue'
import { Button } from '@/components/ui/button'
import { Command, CommandEmpty, CommandGroup, CommandInput, CommandItem, CommandList } from '@/components/ui/command'
import { Popover, PopoverContent, PopoverTrigger } from '@/components/ui/popover'
import { ApiError, listVMs, type VM } from '@/lib/api'

const model = defineModel<string>({ required: true })
const emit = defineEmits<{ expired: [] }>()

const vms = ref<VM[]>([])
const loading = ref(false)
const error = ref<string | null>(null)
const open = ref(false)
const current = computed(() => vms.value.find(v => v.id === model.value))

async function load() {
  loading.value = true
  error.value = null
  try {
    vms.value = await listVMs()
  }
  catch (e) {
    if (e instanceof ApiError && e.status === 401) emit('expired')
    error.value = e instanceof Error ? e.message : 'Could not list your VMs'
  }
  finally {
    loading.value = false
  }
}

function pick(v: VM) {
  open.value = false
  model.value = v.id
}

onMounted(load)
</script>

<template>
  <Popover v-model:open="open">
    <PopoverTrigger as-child>
      <Button
        variant="outline"
        size="sm"
        role="combobox"
        :aria-expanded="open"
        aria-label="VM"
        class="h-8 min-w-0 flex-1 justify-between px-2 font-mono text-xs"
      >
        <span class="truncate">{{ current?.name ?? (model ? 'VM' : 'Pick a VM') }}</span>
        <ChevronsUpDown class="size-3.5 shrink-0 opacity-60" aria-hidden="true" />
      </Button>
    </PopoverTrigger>
    <PopoverContent align="start" class="w-(--reka-popover-trigger-width) min-w-64 p-0">
      <Command>
        <CommandInput placeholder="Search VMs…" class="font-mono text-xs" />
        <CommandList class="max-h-80">
          <CommandEmpty class="font-mono text-xs">{{ loading ? 'Loading…' : error ?? 'No VM found.' }}</CommandEmpty>
          <CommandGroup heading="your vms" class="font-mono">
            <CommandItem v-for="v in vms" :key="v.id" :value="`${v.name} ${v.id}`" class="text-xs" @select="pick(v)">
              <span
                class="size-1.5 shrink-0 rounded-full"
                :class="v.status === 'running' ? 'bg-primary' : 'bg-muted-foreground/40'"
                :title="v.status"
                aria-hidden="true"
              />
              <span class="truncate">{{ v.name }}</span>
              <span class="ml-auto shrink-0 text-muted-foreground">{{ v.status }}</span>
              <Check v-if="v.id === model" class="size-3.5 shrink-0" aria-hidden="true" />
            </CommandItem>
          </CommandGroup>
        </CommandList>
        <div class="border-t p-1">
          <Button variant="ghost" size="sm" class="h-7 w-full justify-start font-mono text-xs" :disabled="loading" @click="load">
            <RotateCw class="size-3.5" :class="loading && 'animate-spin'" aria-hidden="true" />
            Refresh
          </Button>
        </div>
      </Command>
    </PopoverContent>
  </Popover>
</template>
