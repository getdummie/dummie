<script setup lang="ts">
import { Check, ChevronsUpDown, Info } from '@lucide/vue'
import { Button } from '@/components/ui/button'
import { Command, CommandEmpty, CommandGroup, CommandInput, CommandItem, CommandList } from '@/components/ui/command'
import { Popover, PopoverContent, PopoverTrigger } from '@/components/ui/popover'
import { Skeleton } from '@/components/ui/skeleton'
import { Switch } from '@/components/ui/switch'
import type { Integration } from '@/composables/useIntegrations'
import { isGitHubKind, proxyHost } from '@/composables/useIntegrations'

// domain is the fleet domain; each integration answers at <name>.int.<domain>.
const props = defineProps<{ vmId: string, vmName: string, domain: string, shared?: boolean }>()

// What this VM can reach through one integration: exactly the repositories
// picked for it.
interface VMIntegration {
  id: string
  name: string
  kind: string
  instance?: string
  base_url?: string
  readonly: boolean
  all_repos: boolean
  repos?: string[]
}

const api = useIntegrations()
const { authFetch } = useAuth()

const integrations = ref<Integration[]>([])
const attached = ref<Map<string, VMIntegration>>(new Map())
const loading = ref(true)
const error = ref<string | null>(null)
const busy = ref<Record<string, boolean>>({})

const open = ref<string | null>(null)
const choices = ref<Record<string, string[]>>({})
const publicChoices = ref<Record<string, Set<string>>>({})
const choicesLoading = ref(false)
const selected = ref<Set<string>>(new Set())
const saving = ref(false)

async function loadAttached() {
  const res = await authFetch(`/vms/${props.vmId}/integrations`)
  if (!res.ok) throw new Error(`HTTP ${res.status}`)
  const items = (await res.json()).items ?? []
  attached.value = new Map((items as VMIntegration[]).map(i => [i.id, i]))
}

// availableRepos is a live call to github, so it is fetched once per
// integration and kept. inflight keeps a prefetch and an open from both asking.
const inflight = new Map<string, Promise<void>>()

function loadChoices(id: string): Promise<void> {
  if (choices.value[id]) return Promise.resolve()
  const pending = inflight.get(id)
  if (pending) return pending

  const p = api.repoChoices(id)
    .then(({ items, public: pub }) => {
      publicChoices.value = { ...publicChoices.value, [id]: new Set(pub) }
      choices.value = { ...choices.value, [id]: items }
    })
    .finally(() => inflight.delete(id))
  inflight.set(id, p)
  return p
}

async function load() {
  loading.value = true
  error.value = null
  try {
    if (props.shared) {
      await loadAttached()
      return
    }
    const [list] = await Promise.all([api.list(), loadAttached()])
    integrations.value = list
    // Warm the github call while the user is still reading, so opening the
    // editor does not wait on it. A failure here is not worth surfacing: the
    // open path reports it and retries.
    for (const i of list.filter(x => x.connected && isGitHubKind(x.kind))) loadChoices(i.id).catch(() => {})
  }
  catch (e) {
    error.value = e instanceof Error ? e.message : 'Could not load the integrations'
  }
  finally {
    loading.value = false
  }
}
onMounted(load)

// One snippet per host this VM can reach: github once, and each gitlab
// instance it has an integration attached for.
const usageHosts = computed(() => {
  if (!props.domain) return []
  const out = new Map<string, { gitlab: boolean, upstream?: string }>()
  for (const a of attached.value.values()) {
    if (a.kind === 'http') continue
    const name = a.kind === 'gitlab' ? a.instance : 'github'
    if (name) out.set(`${name}.int.${props.domain}`, { gitlab: a.kind === 'gitlab', upstream: a.base_url })
  }
  return [...out].map(([host, u]) => ({ host, ...u }))
})

// The other github kind already attached here, which this one cannot join.
function blockedBy(i: Integration): VMIntegration | undefined {
  if (!isGitHubKind(i.kind) || attached.value.has(i.id)) return undefined
  return [...attached.value.values()].find(a => isGitHubKind(a.kind) && a.kind !== i.kind)
}

function reachable(i: Integration) {
  return attached.value.get(i.id)?.repos ?? []
}

async function toggle(i: Integration, on: boolean) {
  busy.value = { ...busy.value, [i.id]: true }
  error.value = null
  try {
    if (on) await api.attach(i.id, props.vmId)
    else await api.detach(i.id, props.vmId)
    if (!on && open.value === i.id) open.value = null
    await loadAttached()
  }
  catch (e) {
    error.value = e instanceof Error ? e.message : `Could not ${on ? 'attach' : 'detach'} ${i.name}`
  }
  finally {
    const b = { ...busy.value }
    delete b[i.id]
    busy.value = b
  }
}

// An attachment reaches exactly what it names here, so a VM with nothing picked
// reaches nothing: attaching is not itself a grant.
async function setScopeOpen(i: Integration, on: boolean) {
  if (!on) {
    if (open.value === i.id) open.value = null
    return
  }
  open.value = i.id
  error.value = null
  // This VM's own scope, already loaded with the list.
  selected.value = new Set(attached.value.get(i.id)?.repos ?? [])

  choicesLoading.value = !choices.value[i.id]
  try {
    await loadChoices(i.id)
  }
  catch (e) {
    error.value = e instanceof Error ? e.message : 'Could not read the repositories'
    open.value = null
  }
  finally {
    choicesLoading.value = false
  }
}

function privateRepos(id: string): string[] {
  return (choices.value[id] ?? []).filter(r => !publicChoices.value[id]?.has(r))
}

function publicRepos(id: string): string[] {
  return (choices.value[id] ?? []).filter(r => publicChoices.value[id]?.has(r))
}

function pick(repo: string) {
  const next = new Set(selected.value)
  if (next.has(repo)) next.delete(repo)
  else next.add(repo)
  selected.value = next
}

const scopeChanged = computed(() => {
  const saved = new Set(open.value ? attached.value.get(open.value)?.repos ?? [] : [])
  return saved.size !== selected.value.size || [...selected.value].some(r => !saved.has(r))
})

async function saveScope(i: Integration) {
  saving.value = true
  error.value = null
  try {
    await api.setVMRepos(i.id, props.vmId, [...selected.value])
    open.value = null
    await loadAttached()
  }
  catch (e) {
    error.value = e instanceof Error ? e.message : 'Could not save the repositories'
  }
  finally {
    saving.value = false
  }
}
</script>

<template>
  <section aria-labelledby="integrations-heading" class="mt-4 rounded-lg border border-border p-4">
    <div class="flex flex-wrap items-center justify-between gap-3">
      <h2 id="integrations-heading" class="text-sm font-semibold">Integrations</h2>
      <Button v-if="!shared" variant="outline" size="sm" as-child class="font-mono text-xs">
        <NuxtLink to="/integrations">Manage</NuxtLink>
      </Button>
    </div>
    <p class="mt-0.5 max-w-2xl text-xs text-muted-foreground">
      <template v-if="shared">The owner's integrations this VM can use. Only the owner can change them.</template>
      <template v-else>Clone private repositories without ssh keys on the VM, and reach your own HTTP proxies.</template>
    </p>

    <FormError v-if="error" id="vm-integrations-error" :message="error" class="mt-3" />

    <div v-if="loading" class="mt-3 space-y-2" aria-busy="true">
      <Skeleton v-for="n in 2" :key="n" class="h-8 w-full" aria-hidden="true" />
    </div>

    <template v-else-if="shared">
      <p v-if="!attached.size" class="mt-3 text-xs text-muted-foreground">None attached.</p>
      <ul v-else class="mt-3 divide-y divide-border">
        <li v-for="a in attached.values()" :key="a.id" class="py-2.5">
          <p class="text-sm font-medium">
            {{ a.name }}
            <span v-if="a.readonly" class="ml-2 font-mono text-xs font-normal text-muted-foreground">read-only</span>
          </p>
          <p v-if="a.kind === 'gitlab'" class="mt-0.5 text-xs text-muted-foreground">
            Reaches whatever its token can on <span class="font-mono">{{ a.instance }}</span>.
          </p>
          <p v-else-if="a.kind === 'http'" class="mt-0.5 font-mono text-xs text-muted-foreground">
            {{ domain ? proxyHost(a.name, domain) : `${a.name}-u` }}
          </p>
          <ul v-else-if="a.repos?.length" class="mt-1 flex flex-wrap gap-1">
            <li v-for="repo in a.repos" :key="repo" class="rounded-md bg-muted px-1.5 py-0.5 font-mono text-xs text-muted-foreground">
              {{ repo }}
            </li>
          </ul>
        </li>
      </ul>
      <div v-for="u in usageHosts" :key="u.host" class="mt-4">
        <IntegrationUsage :host="u.host" :gitlab="u.gitlab" :upstream="u.upstream" />
      </div>
    </template>

    <p v-else-if="!integrations.length" class="mt-3 text-xs text-muted-foreground">
      You have no integrations yet.
      <NuxtLink to="/integrations" class="underline underline-offset-2">Create one</NuxtLink>
      to clone a private repository from this VM.
    </p>

    <template v-else>
      <ul class="mt-3 divide-y divide-border">
        <li v-for="i in integrations" :key="i.id" class="py-2.5">
          <div class="flex items-center justify-between gap-3">
            <div class="min-w-0">
              <NuxtLink :to="`/integrations/${i.id}`" class="text-sm font-medium underline-offset-4 hover:underline">
                {{ i.name }}
              </NuxtLink>
              <span v-if="i.readonly" class="ml-2 font-mono text-xs text-muted-foreground">read-only</span>
              <p v-if="!i.connected" class="mt-0.5 text-xs text-muted-foreground">
                No GitHub account connected yet, so it grants nothing.
              </p>
              <p v-else-if="blockedBy(i)" class="mt-0.5 text-xs text-muted-foreground">
                Detach <span class="font-mono">{{ blockedBy(i)?.name }}</span> first: a VM can use either the
                GitHub app or a GitHub token, not both.
              </p>
              <p v-else-if="!attached.has(i.id)" class="mt-0.5 text-xs text-muted-foreground">
                Not attached.
              </p>
              <p v-else-if="i.kind === 'http'" class="mt-0.5 break-all text-xs text-muted-foreground">
                <span class="font-mono">{{ domain ? proxyHost(i.name, domain) : `${i.name}-u` }}</span>
                → <span class="font-mono">{{ i.target_url }}</span>
              </p>
              <p v-else-if="i.kind === 'gitlab'" class="mt-0.5 text-xs text-muted-foreground">
                Reaches whatever its token can on <span class="font-mono">{{ i.instance }}</span>.
              </p>
              <p v-else-if="!reachable(i).length" class="mt-0.5 text-xs text-muted-foreground">
                No repositories picked yet, so it grants nothing.
              </p>
              <ul v-else class="mt-1 flex flex-wrap gap-1">
                <li
                  v-for="repo in reachable(i)"
                  :key="repo"
                  class="rounded-md bg-muted px-1.5 py-0.5 font-mono text-xs text-muted-foreground"
                >
                  {{ repo }}
                </li>
              </ul>
            </div>
            <div class="flex shrink-0 items-center gap-2">
              <Popover
                v-if="attached.has(i.id) && isGitHubKind(i.kind)"
                :open="open === i.id"
                @update:open="(v: boolean) => setScopeOpen(i, v)"
              >
                <PopoverTrigger as-child>
                  <Button variant="outline" size="sm" class="font-mono text-xs" :aria-label="`Repositories ${vmName} can reach through ${i.name}`">
                    {{ reachable(i).length ? `${reachable(i).length} ${reachable(i).length === 1 ? 'repository' : 'repositories'}` : 'Repositories' }}
                    <ChevronsUpDown class="size-3.5" aria-hidden="true" />
                  </Button>
                </PopoverTrigger>
                <PopoverContent align="end" class="w-[min(20rem,calc(100vw-2rem))] p-0">
                  <div v-if="choicesLoading" class="space-y-2 p-3" aria-busy="true">
                    <Skeleton v-for="n in 3" :key="n" class="h-4 w-48" aria-hidden="true" />
                  </div>
                  <p v-else-if="!choices[i.id]?.length" class="p-3 text-xs text-muted-foreground">
                    <template v-if="i.kind === 'github-token'">This token reaches no repositories. Change its access on GitHub.</template>
                    <template v-else>This integration covers no repositories yet. Select some on its own page first.</template>
                  </p>
                  <template v-else>
                    <Command>
                      <CommandInput placeholder="Search repositories…" />
                      <CommandList>
                        <CommandEmpty>No matching repository.</CommandEmpty>
                        <CommandGroup v-if="privateRepos(i.id).length" :heading="publicRepos(i.id).length ? 'Private' : undefined">
                          <CommandItem
                            v-for="repo in privateRepos(i.id)"
                            :key="repo"
                            :value="repo"
                            class="gap-2 font-mono text-xs"
                            @select="pick(repo)"
                          >
                            <Check class="size-3.5" :class="selected.has(repo) ? 'opacity-100' : 'opacity-0'" aria-hidden="true" />
                            <span class="truncate">{{ repo }}</span>
                          </CommandItem>
                        </CommandGroup>
                        <CommandGroup v-if="publicRepos(i.id).length">
                          <div class="flex items-center gap-1 px-2 py-1.5 text-xs font-medium text-muted-foreground">
                            Public
                            <Popover>
                              <PopoverTrigger as-child>
                                <button
                                  type="button"
                                  class="rounded-sm p-0.5 hover:text-foreground focus-visible:outline-2 focus-visible:outline-ring"
                                  aria-label="Why public repositories are listed"
                                >
                                  <Info class="size-3.5" aria-hidden="true" />
                                </button>
                              </PopoverTrigger>
                              <PopoverContent side="top" class="w-64 p-3 text-xs">
                                Fine-grained tokens can read every public repository, so these show up too.
                                Pushing still works only where the token was granted write access.
                              </PopoverContent>
                            </Popover>
                          </div>
                          <CommandItem
                            v-for="repo in publicRepos(i.id)"
                            :key="repo"
                            :value="repo"
                            class="gap-2 font-mono text-xs"
                            @select="pick(repo)"
                          >
                            <Check class="size-3.5" :class="selected.has(repo) ? 'opacity-100' : 'opacity-0'" aria-hidden="true" />
                            <span class="truncate">{{ repo }}</span>
                          </CommandItem>
                        </CommandGroup>
                      </CommandList>
                    </Command>
                    <div class="flex items-center justify-between gap-2 border-t border-border p-2">
                      <span class="px-1 text-xs text-muted-foreground">{{ selected.size }} selected</span>
                      <Button size="sm" class="font-mono text-xs" :disabled="saving || !scopeChanged" @click="saveScope(i)">
                        {{ saving ? 'Saving…' : 'Save' }}
                      </Button>
                    </div>
                  </template>
                </PopoverContent>
              </Popover>
              <Switch
                :model-value="attached.has(i.id)"
                :disabled="busy[i.id] || !i.connected || !!blockedBy(i)"
                :aria-label="`Give ${vmName} access to ${i.name}`"
                @update:model-value="(v: boolean) => toggle(i, v)"
              />
            </div>
          </div>

        </li>
      </ul>

      <div v-for="u in usageHosts" :key="u.host" class="mt-4">
        <IntegrationUsage :host="u.host" :gitlab="u.gitlab" :upstream="u.upstream" />
      </div>
    </template>
  </section>
</template>
