<script setup lang="ts">
import { ref } from 'vue'
import { Check, ExternalLink, LogOut, Monitor, Moon, Server, Settings2, Sun } from '@lucide/vue'
import { browser } from 'wxt/browser'
import { Button } from '@/components/ui/button'
import { Command, CommandGroup, CommandItem, CommandList, CommandSeparator } from '@/components/ui/command'
import { Popover, PopoverContent, PopoverTrigger } from '@/components/ui/popover'
import type { AuthUser } from '@/lib/api'
import { settings, type Theme } from '@/lib/settings'

defineProps<{ user: AuthUser }>()
const emit = defineEmits<{ signOut: [], changeServer: [] }>()
const open = ref(false)

const themes: { value: Theme, label: string, icon: typeof Sun }[] = [
  { value: 'system', label: 'System', icon: Monitor },
  { value: 'light', label: 'Light', icon: Sun },
  { value: 'dark', label: 'Dark', icon: Moon },
]

function run(fn: () => void) {
  open.value = false
  fn()
}
</script>

<template>
  <Popover v-model:open="open">
    <PopoverTrigger as-child>
      <Button variant="ghost" size="icon" class="size-8 shrink-0" aria-label="Settings" title="Settings">
        <Settings2 class="size-4" aria-hidden="true" />
      </Button>
    </PopoverTrigger>
    <PopoverContent align="end" class="w-64 p-0">
      <Command>
        <CommandList class="max-h-96">
          <CommandGroup :heading="user.username" class="font-mono">
            <CommandItem value="approve" class="text-xs" @select="settings.autoApprove = !settings.autoApprove">
              <span>Ask before browser actions</span>
              <Check v-if="!settings.autoApprove" class="ml-auto size-3.5" aria-hidden="true" />
            </CommandItem>
            <CommandItem value="console" class="text-xs" @select="run(() => void browser.tabs.create({ url: settings.base }))">
              <ExternalLink class="size-3.5" aria-hidden="true" />
              Open the console
            </CommandItem>
          </CommandGroup>
          <CommandSeparator />
          <CommandGroup heading="theme" class="font-mono">
            <CommandItem v-for="t in themes" :key="t.value" :value="`theme-${t.value}`" class="text-xs" @select="settings.theme = t.value">
              <component :is="t.icon" class="size-3.5" aria-hidden="true" />
              {{ t.label }}
              <Check v-if="settings.theme === t.value" class="ml-auto size-3.5" aria-hidden="true" />
            </CommandItem>
          </CommandGroup>
          <CommandSeparator />
          <CommandGroup class="font-mono">
            <CommandItem value="server" class="text-xs" @select="run(() => emit('changeServer'))">
              <Server class="size-3.5" aria-hidden="true" />
              Use a different dummie
            </CommandItem>
            <CommandItem value="signout" class="text-xs" @select="run(() => emit('signOut'))">
              <LogOut class="size-3.5" aria-hidden="true" />
              Sign out
            </CommandItem>
          </CommandGroup>
        </CommandList>
      </Command>
    </PopoverContent>
  </Popover>
</template>
