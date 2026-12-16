<script setup lang="ts">
import { ArrowLeft, ExternalLink, GitBranch, RefreshCw, TriangleAlert } from '@lucide/vue'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Skeleton } from '@/components/ui/skeleton'
import type { Integration, IntegrationVM, OwnedVM } from '@/composables/useIntegrations'
import { flavorLabel, integrationHost } from '@/composables/useIntegrations'
import type { HTTPProxyForm } from '@/components/HttpProxyFields.vue'
import { emptyProxyForm, proxyFormBody, proxyFormValid } from '@/components/HttpProxyFields.vue'

definePageMeta({ middleware: ['auth'] })

const route = useRoute()
const id = computed(() => String(route.params.id))

const api = useIntegrations()

const item = ref<Integration | null>(null)
const loading = ref(true)
const error = ref<string | null>(null)

const available = ref<string[]>([])
const availableError = ref<string | null>(null)
const availableLoading = ref(false)

// Attaching happens on a VM's own page, so this is a read-only view of who has
// been given access.
const vms = ref<OwnedVM[]>([])
const attachedVMs = ref<IntegrationVM[]>([])
const attached = computed(() => new Set(attachedVMs.value.map(v => v.id)))

// An attachment reaches exactly the repositories picked for it on the VM's own
// page, and nothing when none are.
function vmRepos(vm: IntegrationVM): string[] {
  return vm.repos ?? []
}

useHead(() => ({ title: `${item.value?.name ?? 'integration'}` }))

async function load() {
  loading.value = true
  error.value = null
  try {
    const [i, a, v] = await Promise.all([api.get(id.value), api.attachedVMs(id.value), api.ownedVMs()])
    item.value = i
    attachedVMs.value = a
    vms.value = v
    if (i.kind === 'http') resetProxyForm(i)
    if ((i.kind === 'github' && i.connected) || i.kind === 'github-token') await loadAvailable()
  }
  catch (e) {
    error.value = e instanceof Error ? e.message : 'Could not load the integration'
  }
  finally {
    loading.value = false
  }
}
onMounted(load)

async function loadAvailable() {
  availableLoading.value = true
  availableError.value = null
  try {
    available.value = await api.availableRepos(id.value)
  }
  catch (e) {
    availableError.value = e instanceof Error ? e.message : 'Could not ask GitHub for the repositories'
  }
  finally {
    availableLoading.value = false
  }
}

async function connect() {
  error.value = null
  try {
    window.location.href = await api.installURL(id.value)
  }
  catch (e) {
    error.value = e instanceof Error ? e.message : 'Could not start the GitHub install'
  }
}

const managing = ref(false)

// Which repositories github granted is settled on github, not here, so this
// only works out where that installation lives and sends the browser there.
async function manageOnGitHub() {
  managing.value = true
  error.value = null
  try {
    window.location.href = await api.manageURL(id.value)
  }
  catch (e) {
    error.value = e instanceof Error ? e.message : 'Could not open the installation on GitHub'
    managing.value = false
  }
}

const isGitLab = computed(() => item.value?.kind === 'gitlab')
const isHTTP = computed(() => item.value?.kind === 'http')
const isGitHubToken = computed(() => item.value?.kind === 'github-token')

const proxyForm = ref<HTTPProxyForm>(emptyProxyForm())
const proxySaving = ref(false)
const proxySaved = ref(false)

function resetProxyForm(i: Integration) {
  proxyForm.value = {
    target_url: i.target_url ?? '',
    methods: [...(i.methods ?? [])],
    verify_tls: i.verify_tls ?? true,
    headers: (i.header_names ?? []).map(name => ({ name, value: '', stored: true })),
  }
}

async function saveProxy() {
  proxySaving.value = true
  proxySaved.value = false
  error.value = null
  try {
    await api.updateHTTP(id.value, proxyFormBody(proxyForm.value))
    item.value = await api.get(id.value)
    resetProxyForm(item.value)
    proxySaved.value = true
  }
  catch (e) {
    error.value = e instanceof Error ? e.message : 'Could not save the proxy'
  }
  finally {
    proxySaving.value = false
  }
}

const newToken = ref('')
const tokenSaving = ref(false)
const tokenSaved = ref(false)

async function saveToken() {
  tokenSaving.value = true
  tokenSaved.value = false
  error.value = null
  try {
    const token = newToken.value.trim()
    if (isGitHubToken.value) await api.setGitHubToken(id.value, token)
    else await api.setGitLabToken(id.value, token)
    newToken.value = ''
    tokenSaved.value = true
    item.value = await api.get(id.value)
    if (isGitHubToken.value) await loadAvailable()
  }
  catch (e) {
    error.value = e instanceof Error ? e.message : 'Could not save the token'
  }
  finally {
    tokenSaving.value = false
  }
}

// The usage snippet needs a fleet domain, which comes from a VM's own hostname.
// An attached VM is the accurate source; otherwise any of the user's will do.
const usage = computed(() => {
  const attachedVM = vms.value.find(v => attached.value.has(v.id))
  const name = isHTTP.value ? `${item.value?.name}-u` : isGitLab.value ? item.value?.instance : 'github'
  const host = integrationHost(attachedVM ?? vms.value[0], name)
  const repo = isGitLab.value ? undefined : available.value[0]
  return host ? { host, repo } : null
})
</script>

<template>
  <div class="mx-auto max-w-6xl px-4 py-12 sm:px-6">
    <Button variant="ghost" size="sm" as-child class="-ml-2">
      <NuxtLink to="/integrations">
        <ArrowLeft class="size-4" aria-hidden="true" />
        Integrations
      </NuxtLink>
    </Button>

    <div v-if="loading" class="mt-6 space-y-4" aria-hidden="true">
      <Skeleton class="h-8 w-56" />
      <Skeleton class="h-32 w-full" />
      <Skeleton class="h-48 w-full" />
    </div>

    <template v-else-if="item">
      <div class="mt-4">
        <p class="eyebrow mb-2 text-primary-text">// integrations</p>
        <h1 class="flex flex-wrap items-center gap-2 text-2xl font-semibold tracking-tight sm:text-3xl">
          {{ item.name }}
          <Badge v-if="item.readonly" variant="secondary">Read-only</Badge>
        </h1>
        <p v-if="isHTTP" class="mt-2 break-all text-sm text-muted-foreground">
          HTTP proxy to <span class="font-mono">{{ item.target_url }}</span>.
        </p>
        <p v-else-if="isGitLab" class="mt-2 text-sm text-muted-foreground">
          <template v-if="item.account">Token for <span class="font-mono">{{ item.account }}</span> on </template>
          <template v-else>Token on </template>
          <span class="font-mono">{{ item.instance }}</span>
          (<span class="font-mono break-all">{{ item.base_url }}</span>).
        </p>
        <p v-else-if="isGitHubToken" class="mt-2 text-sm text-muted-foreground">
          Personal access token for <span class="font-mono">{{ item.account }}</span> on GitHub.
        </p>
        <p v-else-if="item.connected" class="mt-2 text-sm text-muted-foreground">
          Connected to <span class="font-mono">{{ item.account }}</span> on GitHub.
        </p>
      </div>

      <Alert v-if="error" variant="destructive" class="mt-6">
        <AlertTitle>Something went wrong</AlertTitle>
        <AlertDescription>{{ error }}</AlertDescription>
      </Alert>

      <Alert v-if="item.suspended" variant="destructive" class="mt-6">
        <AlertTitle>This installation is gone on GitHub</AlertTitle>
        <AlertDescription>
          It was removed or suspended there, so no new tokens can be minted and clones will be
          refused. Reconnect it to restore access.
          <Button variant="secondary" size="sm" class="mt-3" @click="connect">
            <GitBranch class="size-4" aria-hidden="true" />
            Reconnect
          </Button>
        </AlertDescription>
      </Alert>

      <!-- Not connected: nothing else on this page can do anything yet. -->
      <div v-if="!item.connected" class="mt-6 rounded-lg border border-dashed border-border p-10 text-center">
        <GitBranch class="mx-auto size-8 text-muted-foreground" aria-hidden="true" />
        <p class="mt-3 text-sm font-medium">Connect a GitHub account</p>
        <p class="mx-auto mt-1 max-w-md text-sm text-muted-foreground">
          GitHub will ask which account or organisation to install into, and which repositories to
          grant. That choice is the outer bound — this integration can only ever narrow it.
        </p>
        <Button class="mt-4" @click="connect">
          <GitBranch class="size-4" aria-hidden="true" />
          Continue to GitHub
        </Button>
        <p class="mx-auto mt-4 max-w-md text-xs text-muted-foreground">
          If GitHub leaves you on its own settings page instead of returning here, the app has no
          Setup URL configured — ask an admin to add it. If it is already installed on the account
          you want, uninstall it there first: GitHub only runs the setup flow on a fresh install.
        </p>
      </div>

      <template v-else>
        <section v-if="isHTTP" class="mt-8 rounded-lg border border-border p-4 sm:p-6">
          <h2 class="text-lg font-semibold tracking-tight">Proxy</h2>
          <p class="mt-1 max-w-2xl text-sm text-muted-foreground">
            Changes reach attached VMs within a minute; nothing needs restarting.
          </p>
          <form class="mt-4 max-w-2xl" @submit.prevent="saveProxy">
            <HttpProxyFields v-model="proxyForm" id-prefix="proxy" />
            <div class="mt-6 flex flex-wrap items-center gap-3">
              <Button type="submit" :disabled="proxySaving || !proxyFormValid(proxyForm)">
                {{ proxySaving ? 'Saving…' : 'Save' }}
              </Button>
              <p v-if="proxySaved" class="text-sm text-muted-foreground" role="status">Saved.</p>
            </div>
          </form>
        </section>

        <section v-else-if="isGitLab" class="mt-8 rounded-lg border border-border p-4 sm:p-6">
          <h2 class="text-lg font-semibold tracking-tight">Token</h2>
          <p class="mt-1 max-w-2xl text-sm text-muted-foreground">
            VMs reach whatever projects this token can. Replace it here when it expires or is
            rotated; it is checked against {{ flavorLabel(item.flavor) }} before it is saved.
          </p>
          <form class="mt-4 flex flex-col gap-2 sm:flex-row sm:items-end" @submit.prevent="saveToken">
            <div class="min-w-0 flex-1 space-y-1.5">
              <Label for="gitlab-new-token">New access token</Label>
              <Input
                id="gitlab-new-token"
                v-model="newToken"
                type="password"
                :placeholder="item.flavor === 'gitea' ? '' : 'glpat-…'"
                spellcheck="false"
                autocomplete="off"
                class="font-mono text-sm"
              />
            </div>
            <Button type="submit" variant="secondary" :disabled="tokenSaving || !newToken.trim()">
              {{ tokenSaving ? 'Checking…' : 'Replace' }}
            </Button>
          </form>
          <p v-if="tokenSaved" class="mt-2 text-sm text-muted-foreground" role="status">Token replaced.</p>
        </section>

        <template v-else-if="isGitHubToken">
          <section class="mt-8 rounded-lg border border-border p-4 sm:p-6">
            <h2 class="text-lg font-semibold tracking-tight">Token</h2>
            <p class="mt-1 max-w-2xl text-sm text-muted-foreground">
              Each VM reaches only the repositories picked on its own page. Calls that name no
              repository, such as GraphQL from <span class="font-mono">gh</span>, reach whatever this
              token can, so prefer a fine-grained token limited to the repositories you need.
            </p>
            <form class="mt-4 flex flex-col gap-2 sm:flex-row sm:items-end" @submit.prevent="saveToken">
              <div class="min-w-0 flex-1 space-y-1.5">
                <Label for="gh-new-token">New personal access token</Label>
                <Input
                  id="gh-new-token"
                  v-model="newToken"
                  type="password"
                  placeholder="github_pat_…"
                  spellcheck="false"
                  autocomplete="off"
                  class="font-mono text-sm"
                />
              </div>
              <Button type="submit" variant="secondary" :disabled="tokenSaving || !newToken.trim()">
                {{ tokenSaving ? 'Checking…' : 'Replace' }}
              </Button>
            </form>
            <p v-if="tokenSaved" class="mt-2 text-sm text-muted-foreground" role="status">Token replaced.</p>
          </section>

          <section class="mt-6 rounded-lg border border-border p-4 sm:p-6">
            <div class="flex flex-wrap items-start justify-between gap-3">
              <h2 class="text-lg font-semibold tracking-tight">Repositories this token reaches</h2>
              <Button variant="ghost" size="sm" :disabled="availableLoading" @click="loadAvailable">
                <RefreshCw class="size-3.5" :class="availableLoading && 'animate-spin'" aria-hidden="true" />
                Refresh
              </Button>
            </div>
            <Alert v-if="availableError" variant="destructive" class="mt-4">
              <AlertTitle>Could not reach GitHub</AlertTitle>
              <AlertDescription>{{ availableError }}</AlertDescription>
            </Alert>
            <div v-if="availableLoading" class="mt-4 space-y-2" aria-hidden="true">
              <Skeleton v-for="n in 3" :key="n" class="h-6 w-64" />
            </div>
            <p v-else-if="!available.length && !availableError" class="mt-4 text-sm text-muted-foreground">
              This token reaches no repositories. Change its access on GitHub, then refresh.
            </p>
            <ul v-else class="mt-4 space-y-1.5">
              <li v-for="repo in available" :key="repo" class="font-mono text-sm">{{ repo }}</li>
            </ul>
          </section>
        </template>

        <section v-else class="mt-8 rounded-lg border border-border p-4 sm:p-6">
          <div class="flex flex-wrap items-start justify-between gap-3">
            <h2 class="text-lg font-semibold tracking-tight">Repositories</h2>
            <div class="flex shrink-0 flex-wrap items-center gap-2">
              <Button variant="ghost" size="sm" :disabled="availableLoading" @click="loadAvailable">
                <RefreshCw class="size-3.5" :class="availableLoading && 'animate-spin'" aria-hidden="true" />
                Refresh
              </Button>
              <Button variant="secondary" size="sm" :disabled="managing" @click="manageOnGitHub">
                <ExternalLink class="size-3.5" aria-hidden="true" />
                {{ managing ? 'Opening GitHub…' : 'Change access on GitHub' }}
              </Button>
            </div>
          </div>

          <Alert v-if="availableError" variant="destructive" class="mt-4">
            <AlertTitle>Could not reach GitHub</AlertTitle>
            <AlertDescription>{{ availableError }}</AlertDescription>
          </Alert>

          <div v-if="availableLoading" class="mt-4 space-y-2" aria-hidden="true">
            <Skeleton v-for="n in 3" :key="n" class="h-6 w-64" />
          </div>

          <p v-else-if="!available.length" class="mt-4 text-sm text-muted-foreground">
            GitHub granted this installation no repositories. Use
            <span class="font-medium">Change access on GitHub</span> above, then refresh.
          </p>

          <ul v-else class="mt-4 space-y-1.5">
            <li v-for="repo in available" :key="repo" class="font-mono text-sm">{{ repo }}</li>
          </ul>
        </section>

        <section class="mt-6 rounded-lg border border-border p-4 sm:p-6">
          <h2 class="text-lg font-semibold tracking-tight">Attached VMs</h2>
          <p class="mt-1 max-w-2xl text-sm text-muted-foreground">
            To grant or revoke access, open a VM and use its own integrations section.
          </p>

          <ul v-if="attachedVMs.length" class="mt-4 divide-y divide-border">
            <li
              v-for="vm in attachedVMs"
              :key="vm.id"
              class="flex flex-col gap-1.5 py-2.5 sm:flex-row sm:items-start sm:justify-between sm:gap-4"
            >
              <div class="min-w-0">
                <NuxtLink :to="`/vms/${vm.id}`" class="truncate text-sm font-medium hover:underline">
                  {{ vm.name }}
                </NuxtLink>
                <p class="font-mono text-xs text-muted-foreground">{{ vm.ip }}</p>
              </div>
              <p v-if="isGitLab || isHTTP" class="sr-only">attached</p>
              <p v-else-if="!vmRepos(vm).length" class="shrink-0 text-xs text-muted-foreground">
                no repositories
              </p>
              <ul v-else class="flex flex-wrap gap-x-3 gap-y-1 sm:max-w-[60%] sm:justify-end">
                <li v-for="repo in vmRepos(vm)" :key="repo" class="font-mono text-xs text-muted-foreground">
                  {{ repo }}
                </li>
              </ul>
            </li>
          </ul>

          <div v-else class="mt-4 flex items-start gap-2 rounded-md bg-muted/40 p-3 text-sm">
            <TriangleAlert class="mt-0.5 size-4 shrink-0 text-muted-foreground" aria-hidden="true" />
            <p class="text-muted-foreground">
              Attached to no VMs, so this integration currently grants nothing.
              <template v-if="vms.length">
                Open a
                <NuxtLink to="/vms" class="underline underline-offset-2">VM</NuxtLink>
                to give it access.
              </template>
              <template v-else>
                You have no VMs yet —
                <NuxtLink to="/vms" class="underline underline-offset-2">create one</NuxtLink>.
              </template>
            </p>
          </div>
        </section>

        <section v-if="usage" class="mt-6 rounded-lg border border-border p-4 sm:p-6">
          <h2 class="text-lg font-semibold tracking-tight">Using it</h2>
          <div class="mt-4">
            <template v-if="isHTTP">
              <p class="text-xs text-muted-foreground">From inside an attached VM</p>
              <pre class="mt-1 overflow-x-auto rounded-md bg-muted px-3 py-2 font-mono text-xs">curl https://{{ usage.host }}/</pre>
            </template>
            <IntegrationUsage v-else :host="usage.host" :repo="usage.repo" :gitlab="isGitLab" :upstream="item?.base_url" />
          </div>
        </section>
      </template>
    </template>

    <Alert v-else variant="destructive" class="mt-6">
      <AlertTitle>Not found</AlertTitle>
      <AlertDescription>{{ error || 'No such integration.' }}</AlertDescription>
    </Alert>
  </div>
</template>
