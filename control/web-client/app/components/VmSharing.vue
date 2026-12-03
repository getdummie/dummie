<script setup lang="ts">
import { UserPlus, X } from '@lucide/vue'
import { useDebounceFn } from '@vueuse/core'
import { Button } from '@/components/ui/button'
import { Command, CommandEmpty, CommandGroup, CommandInput, CommandItem, CommandList } from '@/components/ui/command'
import { Popover, PopoverContent, PopoverTrigger } from '@/components/ui/popover'
import { Skeleton } from '@/components/ui/skeleton'

const props = defineProps<{ vmId: string, vmName: string, owner: string, shared: boolean }>()

interface Share {
  user_id: string
  username: string
  first_name: string
  last_name: string
}

const { user, authFetch } = useAuth()

const shares = ref<Share[]>([])
const loading = ref(true)
const error = ref<string | null>(null)
const busy = ref<string | null>(null)

const open = ref(false)
const term = ref('')
const results = ref<Share[]>([])
const searching = ref(false)

async function readMessage(res: Response) {
  try {
    const b = await res.json()
    return typeof b?.message === 'string' ? b.message : `HTTP ${res.status}`
  }
  catch {
    return `HTTP ${res.status}`
  }
}

function fullName(s: { first_name: string, last_name: string }) {
  return `${s.first_name} ${s.last_name}`.trim()
}

async function load() {
  loading.value = true
  error.value = null
  try {
    const res = await authFetch(`/vms/${props.vmId}/shares`)
    if (!res.ok) throw new Error(await readMessage(res))
    shares.value = await res.json()
  }
  catch (e) {
    error.value = e instanceof Error ? e.message : 'Could not load who this VM is shared with'
  }
  finally {
    loading.value = false
  }
}
onMounted(load)

const search = useDebounceFn(async (q: string) => {
  if (q.trim().length < 2) {
    results.value = []
    searching.value = false
    return
  }
  try {
    const res = await authFetch(`/users/search?q=${encodeURIComponent(q.trim())}`)
    if (!res.ok) throw new Error(await readMessage(res))
    if (q === term.value) {
      results.value = ((await res.json()) as (Omit<Share, 'user_id'> & { id: string })[])
        .map(u => ({ user_id: u.id, username: u.username, first_name: u.first_name, last_name: u.last_name }))
    }
  }
  catch {
    results.value = []
  }
  finally {
    if (q === term.value) searching.value = false
  }
}, 250)

function onSearch(e: Event) {
  term.value = (e.target as HTMLInputElement).value
  searching.value = true
  search(term.value)
}

const candidates = computed(() => results.value.filter(r => !shares.value.some(s => s.user_id === r.user_id)))

async function add(u: Share) {
  open.value = false
  busy.value = u.user_id
  error.value = null
  try {
    const res = await authFetch(`/vms/${props.vmId}/shares`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ user_id: u.user_id }),
    })
    if (!res.ok) throw new Error(await readMessage(res))
    await load()
  }
  catch (e) {
    error.value = e instanceof Error ? e.message : 'Could not share this VM'
  }
  finally {
    busy.value = null
  }
}

async function remove(userID: string) {
  busy.value = userID
  error.value = null
  try {
    const res = await authFetch(`/vms/${props.vmId}/shares/${userID}`, { method: 'DELETE' })
    if (!res.ok) throw new Error(await readMessage(res))
    if (userID === user.value?.id) {
      await navigateTo('/vms')
      return
    }
    shares.value = shares.value.filter(s => s.user_id !== userID)
  }
  catch (e) {
    error.value = e instanceof Error ? e.message : 'Could not stop sharing this VM'
  }
  finally {
    busy.value = null
  }
}

watch(open, (v) => {
  if (!v) {
    term.value = ''
    results.value = []
  }
})
</script>

<template>
  <section aria-labelledby="sharing-heading" class="mt-4 rounded-lg border border-border p-4">
    <div class="flex flex-wrap items-start justify-between gap-3">
      <div>
        <h2 id="sharing-heading" class="text-sm font-semibold">Sharing</h2>
        <p class="mt-0.5 max-w-2xl text-xs text-muted-foreground">
          <template v-if="shared">
            <span class="font-mono text-foreground">{{ owner || 'a deleted user' }}</span> shared this VM with you.
            You can use and configure it, but only they can delete it, move it, or change who has it.
          </template>
          <template v-else>
            People you share with can use and configure this VM with their own SSH key, but cannot
            delete it, move it, or share it further. It keeps using your quota, LLM keys and integrations.
          </template>
        </p>
      </div>

      <Button
        v-if="shared && user"
        variant="outline"
        size="sm"
        class="font-mono text-xs text-destructive hover:text-destructive"
        :disabled="busy === user.id"
        @click="remove(user.id)"
      >
        {{ busy === user.id ? 'Leaving…' : 'Leave' }}
      </Button>

      <Popover v-else-if="!shared" v-model:open="open">
        <PopoverTrigger as-child>
          <Button variant="outline" size="sm" class="font-mono text-xs" role="combobox" :aria-expanded="open">
            <UserPlus class="size-4" aria-hidden="true" />
            Share
          </Button>
        </PopoverTrigger>
        <PopoverContent align="end" class="w-72 p-0">
          <Command>
            <CommandInput placeholder="Username, name or email…" @input="onSearch" />
            <CommandList>
              <CommandEmpty>
                {{ term.trim().length < 2 ? 'Type at least 2 characters.' : searching ? 'Searching…' : 'No one matches that.' }}
              </CommandEmpty>
              <CommandGroup>
                <!-- the term is part of the value so a whole-email match is not filtered out again here -->
                <CommandItem
                  v-for="u in candidates"
                  :key="u.user_id"
                  :value="`${u.username} ${fullName(u)} ${term}`"
                  @select="add(u)"
                >
                  <span class="min-w-0">
                    <span class="block truncate font-mono text-xs">{{ u.username }}</span>
                    <span v-if="fullName(u)" class="block truncate text-xs text-muted-foreground">{{ fullName(u) }}</span>
                  </span>
                </CommandItem>
              </CommandGroup>
            </CommandList>
          </Command>
        </PopoverContent>
      </Popover>
    </div>

    <FormError v-if="error" id="vm-sharing-error" :message="error" class="mt-3" />

    <div v-if="loading" class="mt-3 space-y-2" aria-busy="true">
      <Skeleton v-for="n in 2" :key="n" class="h-8 w-full" aria-hidden="true" />
    </div>

    <p v-else-if="!shares.length" class="mt-3 text-xs text-muted-foreground">
      Not shared with anyone.
    </p>

    <ul v-else class="mt-3 divide-y divide-border">
      <li v-for="s in shares" :key="s.user_id" class="flex items-center justify-between gap-3 py-2">
        <span class="min-w-0">
          <span class="block truncate font-mono text-xs">
            {{ s.username }}<span v-if="s.user_id === user?.id" class="text-muted-foreground"> (you)</span>
          </span>
          <span v-if="fullName(s)" class="block truncate text-xs text-muted-foreground">{{ fullName(s) }}</span>
        </span>
        <Button
          v-if="!shared"
          variant="ghost"
          size="icon"
          class="size-7 shrink-0"
          :disabled="busy === s.user_id"
          :aria-label="`Stop sharing ${vmName} with ${s.username}`"
          @click="remove(s.user_id)"
        >
          <X class="size-4" aria-hidden="true" />
        </Button>
      </li>
    </ul>
  </section>
</template>
