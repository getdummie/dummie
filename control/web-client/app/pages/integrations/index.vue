<script setup lang="ts">
import { GitBranch, Globe, KeyRound, Plus, Trash2, TriangleAlert } from '@lucide/vue'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogClose,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Skeleton } from '@/components/ui/skeleton'
import { Switch } from '@/components/ui/switch'
import type { GitLabInstance, Integration } from '@/composables/useIntegrations'
import { flavorLabel } from '@/composables/useIntegrations'
import type { HTTPProxyForm } from '@/components/HttpProxyFields.vue'
import { emptyProxyForm, proxyFormBody, proxyFormValid } from '@/components/HttpProxyFields.vue'

definePageMeta({ middleware: ['auth'] })
useHead({ title: 'integrations' })

const api = useIntegrations()

const items = ref<Integration[]>([])
const loading = ref(true)
const error = ref<string | null>(null)

async function load() {
  loading.value = true
  error.value = null
  try {
    items.value = await api.list()
  }
  catch (e) {
    error.value = e instanceof Error ? e.message : 'Could not load integrations'
  }
  finally {
    loading.value = false
  }
}
onMounted(load)

const pickOpen = ref(false)
const addOpen = ref(false)
const name = ref('')
const creating = ref(false)

// Mirrors the integrations_name_shape constraint, so a bad name is caught here
// rather than as a server error.
const nameValid = computed(() => /^[a-z0-9]+(-[a-z0-9]+)*$/.test(name.value) && name.value.length >= 3 && name.value.length <= 52)

const gitlabInstances = ref<GitLabInstance[]>([])
const githubApp = ref(false)

async function openPicker() {
  error.value = null
  pickOpen.value = true
  const [instances, app] = await Promise.allSettled([api.gitlabInstances(), api.githubAppConfigured()])
  gitlabInstances.value = instances.status === 'fulfilled' ? instances.value : []
  githubApp.value = app.status === 'fulfilled' && app.value
}

const gitlabOpen = ref(false)
const gitlabInstance = ref<GitLabInstance | null>(null)
const gitlabToken = ref('')
const gitlabReadonly = ref(false)
const gitlabError = ref<string | null>(null)

async function pickGitLab(i: GitLabInstance) {
  pickOpen.value = false
  gitlabInstance.value = i
  name.value = ''
  gitlabToken.value = ''
  gitlabReadonly.value = false
  gitlabError.value = null
  await nextTick()
  gitlabOpen.value = true
}

async function createGitLab() {
  if (!gitlabInstance.value) return
  creating.value = true
  gitlabError.value = null
  try {
    const created = await api.createGitLab({
      name: name.value.trim(),
      instance_id: gitlabInstance.value.id,
      token: gitlabToken.value.trim(),
      readonly: gitlabReadonly.value,
    })
    gitlabOpen.value = false
    await navigateTo(`/integrations/${created.id}`)
  }
  catch (e) {
    gitlabError.value = e instanceof Error ? e.message : 'Could not create the integration'
  }
  finally {
    creating.value = false
  }
}

const ghTokenOpen = ref(false)
const ghToken = ref('')
const ghTokenReadonly = ref(false)
const ghTokenError = ref<string | null>(null)

async function pickGitHubToken() {
  pickOpen.value = false
  name.value = ''
  ghToken.value = ''
  ghTokenReadonly.value = false
  ghTokenError.value = null
  await nextTick()
  ghTokenOpen.value = true
}

async function createGitHubToken() {
  creating.value = true
  ghTokenError.value = null
  try {
    const created = await api.createGitHubToken({
      name: name.value.trim(),
      token: ghToken.value.trim(),
      readonly: ghTokenReadonly.value,
    })
    ghTokenOpen.value = false
    await navigateTo(`/integrations/${created.id}`)
  }
  catch (e) {
    ghTokenError.value = e instanceof Error ? e.message : 'Could not create the integration'
  }
  finally {
    creating.value = false
  }
}

const httpOpen = ref(false)
const httpForm = ref<HTTPProxyForm>(emptyProxyForm())
const httpError = ref<string | null>(null)

async function pickHTTP() {
  pickOpen.value = false
  name.value = ''
  httpForm.value = emptyProxyForm()
  httpError.value = null
  await nextTick()
  httpOpen.value = true
}

async function createHTTP() {
  creating.value = true
  httpError.value = null
  try {
    const created = await api.createHTTP({ name: name.value.trim(), ...proxyFormBody(httpForm.value) })
    httpOpen.value = false
    await navigateTo(`/integrations/${created.id}`)
  }
  catch (e) {
    httpError.value = e instanceof Error ? e.message : 'Could not create the proxy'
  }
  finally {
    creating.value = false
  }
}

// nextTick so the picker has finished closing before the next dialog opens.
async function pickGitHub() {
  pickOpen.value = false
  name.value = ''
  await nextTick()
  addOpen.value = true
}

// A real navigation, not a fetch: the install URL is on github.com.
async function create() {
  creating.value = true
  error.value = null
  try {
    const created = await api.create(name.value.trim())
    window.location.href = await api.installURL(created.id)
  }
  catch (e) {
    error.value = e instanceof Error ? e.message : 'Could not create the integration'
    creating.value = false
    addOpen.value = false
    await load()
  }
}

const removing = ref<Integration | null>(null)
const removeBusy = ref(false)

async function remove() {
  if (!removing.value) return
  removeBusy.value = true
  error.value = null
  try {
    await api.remove(removing.value.id)
    removing.value = null
    await load()
  }
  catch (e) {
    error.value = e instanceof Error ? e.message : 'Could not delete the integration'
  }
  finally {
    removeBusy.value = false
  }
}

const failedInstall = computed(() => {
  const reason = useRoute().query.error
  if (typeof reason !== 'string') return null
  return {
    missing_state: 'That install link was incomplete. Start again from this page.',
    expired_state: 'That install link had expired. Start again from this page.',
    awaiting_approval: 'GitHub is waiting for an organisation admin to approve the install.',
    missing_installation: 'GitHub did not say which installation was created. Try again.',
    no_app: 'No GitHub app is configured on this control server yet. Ask an admin.',
    github_unreachable: 'GitHub could not be reached. Try again.',
    save_failed: 'The installation could not be recorded. Try again.',
  }[reason] ?? 'The GitHub install did not complete.'
})
</script>

<template>
  <div class="mx-auto max-w-6xl px-4 py-12 sm:px-6">
    <div class="flex flex-wrap items-end justify-between gap-3">
      <div>
        <p class="eyebrow mb-2 text-primary-text">// integrations</p>
        <h1 class="text-2xl font-semibold tracking-tight sm:text-3xl">Integrations</h1>
      </div>
      <Button v-if="items.length" class="shrink-0" @click="openPicker">
        <Plus class="size-4" aria-hidden="true" />
        New integration
      </Button>
    </div>

    <Alert v-if="failedInstall" variant="destructive" class="mt-6">
      <AlertTitle>GitHub install did not finish</AlertTitle>
      <AlertDescription>{{ failedInstall }}</AlertDescription>
    </Alert>

    <Alert v-if="error" variant="destructive" class="mt-6">
      <AlertTitle>Something went wrong</AlertTitle>
      <AlertDescription>{{ error }}</AlertDescription>
    </Alert>

    <div class="mt-6" aria-live="polite" :aria-busy="loading">
      <template v-if="loading">
        <div class="divide-y divide-border rounded-lg border border-border">
          <div v-for="n in 2" :key="n" class="space-y-2 p-4" aria-hidden="true">
            <Skeleton class="h-4 w-40" />
            <Skeleton class="h-3 w-full max-w-md" />
          </div>
        </div>
      </template>

      <div v-else-if="!items.length" class="rounded-lg border border-dashed border-border p-10 text-center">
        <GitBranch class="mx-auto size-8 text-muted-foreground" aria-hidden="true" />
        <p class="mt-3 text-sm font-medium">No integrations yet</p>
        <p class="mx-auto mt-1 max-w-md text-sm text-muted-foreground">
          Create one, connect a GitHub account or a GitLab token, then attach it to the VMs that
          should be able to reach those repositories. It grants nothing until you attach it.
        </p>
        <Button class="mt-4" @click="openPicker">
          <Plus class="size-4" aria-hidden="true" />
          New integration
        </Button>
      </div>

      <div v-else class="divide-y divide-border rounded-lg border border-border">
        <div
          v-for="i in items"
          :key="i.id"
          class="flex flex-col gap-3 p-4 sm:flex-row sm:items-center sm:gap-4"
        >
          <div class="min-w-0 flex-1">
            <p class="flex flex-wrap items-center gap-2 text-sm font-medium">
              <NuxtLink :to="`/integrations/${i.id}`" class="hover:underline">{{ i.name }}</NuxtLink>
              <Badge v-if="i.kind === 'gitlab'" variant="outline" class="font-mono">{{ i.instance }}</Badge>
              <Badge v-if="i.kind === 'http'" variant="outline">HTTP proxy</Badge>
              <Badge v-if="i.kind === 'github-token'" variant="outline">GitHub token</Badge>
              <Badge v-if="!i.connected" variant="outline">Not connected</Badge>
              <Badge v-if="i.suspended" variant="destructive">
                <TriangleAlert class="size-3" aria-hidden="true" />
                Removed on GitHub
              </Badge>
              <Badge v-if="i.readonly" variant="secondary">Read-only</Badge>
            </p>
            <p class="mt-1 text-sm text-muted-foreground">
              <template v-if="i.kind === 'http'">
                <span class="break-all font-mono text-xs">{{ i.target_url }}</span>
                ·
                <span :class="i.vm_count === 0 && 'text-foreground'">
                  {{ i.vm_count }} {{ i.vm_count === 1 ? 'VM' : 'VMs' }}
                </span>
              </template>
              <template v-else-if="i.kind === 'gitlab' || i.kind === 'github-token'">
                <span v-if="i.account" class="font-mono text-xs">{{ i.account }} ·</span>
                <span :class="i.vm_count === 0 && 'text-foreground'">
                  {{ i.vm_count }} {{ i.vm_count === 1 ? 'VM' : 'VMs' }}
                </span>
              </template>
              <template v-else-if="i.connected">
                <span class="font-mono text-xs">{{ i.account }}</span>
                ·
                {{ i.all_repos ? 'every repository' : `${i.repo_count} ${i.repo_count === 1 ? 'repository' : 'repositories'}` }}
                ·
                <span :class="i.vm_count === 0 && 'text-foreground'">
                  {{ i.vm_count }} {{ i.vm_count === 1 ? 'VM' : 'VMs' }}
                </span>
              </template>
              <template v-else>
                Connect a GitHub account to finish setting this up.
              </template>
            </p>
            <p v-if="i.connected && i.vm_count === 0" class="mt-1 text-xs text-muted-foreground">
              Attached to no VMs, so it currently grants nothing.
            </p>
          </div>

          <div class="flex shrink-0 items-center gap-2">
            <Button variant="secondary" size="sm" as-child>
              <NuxtLink :to="`/integrations/${i.id}`">Configure</NuxtLink>
            </Button>
            <Button
              variant="ghost"
              size="sm"
              class="text-destructive hover:text-destructive"
              :aria-label="`Delete ${i.name}`"
              @click="removing = i"
            >
              <Trash2 class="size-4" aria-hidden="true" />
            </Button>
          </div>
        </div>
      </div>
    </div>

    <LLMKeys class="mt-12" />

    <section class="mt-12">
      <p class="eyebrow mb-2 text-primary-text">// integrations · llm usage</p>
      <h2 class="text-xl font-semibold tracking-tight">Global key usage</h2>
      <p class="mt-2 max-w-2xl text-sm text-muted-foreground">
        What your VMs used through the shared <span class="font-mono text-xs">@global</span> keys.
        Your own keys are not tracked here.
      </p>
      <LLMUsageReport endpoint="/me/llm-usage" class="mt-6" />
    </section>

    <Dialog v-model:open="pickOpen">
      <DialogContent class="sm:max-w-md">
        <DialogHeader>
          <DialogTitle>New integration</DialogTitle>
          <DialogDescription>Pick what to connect.</DialogDescription>
        </DialogHeader>

        <div class="mt-4">
          <button
            v-if="githubApp"
            type="button"
            class="mb-2 flex w-full items-center gap-3 rounded-lg border border-border p-4 text-left transition-colors hover:bg-muted focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
            @click="pickGitHub"
          >
            <GitBranch class="size-5 shrink-0 text-muted-foreground" aria-hidden="true" />
            <span class="min-w-0">
              <span class="block text-sm font-medium">GitHub</span>
              <span class="block text-xs text-muted-foreground">Clone private repositories from a VM.</span>
            </span>
          </button>
          <button
            type="button"
            class="flex w-full items-center gap-3 rounded-lg border border-border p-4 text-left transition-colors hover:bg-muted focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
            @click="pickGitHubToken"
          >
            <KeyRound class="size-5 shrink-0 text-muted-foreground" aria-hidden="true" />
            <span class="min-w-0">
              <span class="block text-sm font-medium">GitHub · token</span>
              <span class="block text-xs text-muted-foreground">Use your own personal access token instead of the GitHub app.</span>
            </span>
          </button>
          <button
            v-for="g in gitlabInstances"
            :key="g.id"
            type="button"
            class="mt-2 flex w-full items-center gap-3 rounded-lg border border-border p-4 text-left transition-colors hover:bg-muted focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
            @click="pickGitLab(g)"
          >
            <GitBranch class="size-5 shrink-0 text-muted-foreground" aria-hidden="true" />
            <span class="min-w-0">
              <span class="block text-sm font-medium">{{ flavorLabel(g.flavor) }} · {{ g.name }}</span>
              <span class="block truncate font-mono text-xs text-muted-foreground">{{ g.base_url }}</span>
            </span>
          </button>
          <button
            type="button"
            class="mt-2 flex w-full items-center gap-3 rounded-lg border border-border p-4 text-left transition-colors hover:bg-muted focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
            @click="pickHTTP"
          >
            <Globe class="size-5 shrink-0 text-muted-foreground" aria-hidden="true" />
            <span class="min-w-0">
              <span class="block text-sm font-medium">HTTP proxy</span>
              <span class="block text-xs text-muted-foreground">Reach any HTTP service from a VM, with headers added on the way.</span>
            </span>
          </button>
        </div>
      </DialogContent>
    </Dialog>

    <Dialog v-model:open="addOpen">
      <DialogContent>
        <form @submit.prevent="create">
          <DialogHeader>
            <DialogTitle>GitHub Integration</DialogTitle>
            <DialogDescription>
              GitHub will ask which account and which repositories to grant.
            </DialogDescription>
          </DialogHeader>

          <div class="mt-4 space-y-1.5">
            <Label for="integration-name">Name</Label>
            <Input
              id="integration-name"
              v-model="name"
              placeholder="work"
              spellcheck="false"
              autocomplete="off"
              class="font-mono text-sm"
            />
            <p class="text-xs text-muted-foreground">
              Lowercase letters, digits and single dashes, 3 to 52 characters.
            </p>
          </div>

          <DialogFooter class="mt-6">
            <DialogClose as-child>
              <Button type="button" variant="secondary">Cancel</Button>
            </DialogClose>
            <Button type="submit" :disabled="creating || !nameValid">
              {{ creating ? 'Opening GitHub…' : 'Continue to GitHub' }}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>

    <Dialog v-model:open="gitlabOpen">
      <DialogContent>
        <form @submit.prevent="createGitLab">
          <DialogHeader>
            <DialogTitle>{{ flavorLabel(gitlabInstance?.flavor) }} Integration · {{ gitlabInstance?.name }}</DialogTitle>
            <DialogDescription>
              Create an access token on
              <span class="font-mono">{{ gitlabInstance?.base_url }}</span>
              <template v-if="gitlabInstance?.flavor === 'gitea'">
                with <span class="font-mono">repository</span> read permission, and write to push.
              </template>
              <template v-else>
                with the <span class="font-mono">read_repository</span> scope, and
                <span class="font-mono">write_repository</span> to push.
              </template>
              It stays on the control server; VMs never see it.
            </DialogDescription>
          </DialogHeader>

          <Alert v-if="gitlabError" variant="destructive" class="mt-4">
            <AlertDescription>{{ gitlabError }}</AlertDescription>
          </Alert>

          <div class="mt-4 space-y-4">
            <div class="space-y-1.5">
              <Label for="gitlab-integration-name">Name</Label>
              <Input
                id="gitlab-integration-name"
                v-model="name"
                placeholder="work"
                spellcheck="false"
                autocomplete="off"
                class="font-mono text-sm"
              />
              <p class="text-xs text-muted-foreground">
                Lowercase letters, digits and single dashes, 3 to 52 characters.
              </p>
            </div>
            <div class="space-y-1.5">
              <Label for="gitlab-token">Access token</Label>
              <Input
                id="gitlab-token"
                v-model="gitlabToken"
                type="password"
                :placeholder="gitlabInstance?.flavor === 'gitea' ? '' : 'glpat-…'"
                spellcheck="false"
                autocomplete="off"
                class="font-mono text-sm"
              />
            </div>
            <div class="flex items-center justify-between gap-3">
              <Label for="gitlab-readonly" class="font-normal">Read-only — refuse pushes</Label>
              <Switch id="gitlab-readonly" v-model="gitlabReadonly" />
            </div>
          </div>

          <DialogFooter class="mt-6">
            <DialogClose as-child>
              <Button type="button" variant="secondary">Cancel</Button>
            </DialogClose>
            <Button type="submit" :disabled="creating || !nameValid || !gitlabToken.trim()">
              {{ creating ? 'Checking token…' : 'Add' }}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>

    <Dialog v-model:open="ghTokenOpen">
      <DialogContent>
        <form @submit.prevent="createGitHubToken">
          <DialogHeader>
            <DialogTitle>GitHub token Integration</DialogTitle>
            <DialogDescription>
              Create a fine-grained token on GitHub with <span class="font-mono">Contents</span> read
              access to the repositories you need, and write to push. A classic token needs the
              <span class="font-mono">repo</span> scope. It stays on the control server; VMs never see it.
            </DialogDescription>
          </DialogHeader>

          <Alert v-if="ghTokenError" variant="destructive" class="mt-4">
            <AlertDescription>{{ ghTokenError }}</AlertDescription>
          </Alert>

          <div class="mt-4 space-y-4">
            <div class="space-y-1.5">
              <Label for="gh-token-integration-name">Name</Label>
              <Input
                id="gh-token-integration-name"
                v-model="name"
                placeholder="work"
                spellcheck="false"
                autocomplete="off"
                class="font-mono text-sm"
              />
              <p class="text-xs text-muted-foreground">
                Lowercase letters, digits and single dashes, 3 to 52 characters.
              </p>
            </div>
            <div class="space-y-1.5">
              <Label for="gh-token">Personal access token</Label>
              <Input
                id="gh-token"
                v-model="ghToken"
                type="password"
                placeholder="github_pat_…"
                spellcheck="false"
                autocomplete="off"
                class="font-mono text-sm"
              />
            </div>
            <div class="flex items-center justify-between gap-3">
              <Label for="gh-token-readonly" class="font-normal">Read-only — refuse pushes</Label>
              <Switch id="gh-token-readonly" v-model="ghTokenReadonly" />
            </div>
          </div>

          <DialogFooter class="mt-6">
            <DialogClose as-child>
              <Button type="button" variant="secondary">Cancel</Button>
            </DialogClose>
            <Button type="submit" :disabled="creating || !nameValid || !ghToken.trim()">
              {{ creating ? 'Checking token…' : 'Add' }}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>

    <Dialog v-model:open="httpOpen">
      <DialogContent class="max-h-[90dvh] overflow-y-auto sm:max-w-lg">
        <form @submit.prevent="createHTTP">
          <DialogHeader>
            <DialogTitle>HTTP proxy</DialogTitle>
            <DialogDescription>
              Attached VMs reach it at
              <span class="font-mono">{{ name.trim() || 'name' }}-u.int.&lt;your domain&gt;</span>.
            </DialogDescription>
          </DialogHeader>

          <Alert v-if="httpError" variant="destructive" class="mt-4">
            <AlertDescription>{{ httpError }}</AlertDescription>
          </Alert>

          <div class="mt-4 space-y-4">
            <div class="space-y-1.5">
              <Label for="http-integration-name">Name</Label>
              <Input
                id="http-integration-name"
                v-model="name"
                placeholder="jira"
                spellcheck="false"
                autocomplete="off"
                class="font-mono text-sm"
              />
              <p class="text-xs text-muted-foreground">
                Becomes the hostname, so it is unique across every user and cannot be changed later.
                Lowercase letters, digits and single dashes, 3 to 52 characters.
              </p>
            </div>
            <HttpProxyFields v-model="httpForm" id-prefix="new-proxy" />
          </div>

          <DialogFooter class="mt-6">
            <DialogClose as-child>
              <Button type="button" variant="secondary">Cancel</Button>
            </DialogClose>
            <Button type="submit" :disabled="creating || !nameValid || !proxyFormValid(httpForm)">
              {{ creating ? 'Creating…' : 'Create' }}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>

    <Dialog :open="!!removing" @update:open="(v: boolean) => { if (!v) removing = null }">
      <DialogContent>
        <DialogHeader>
          <DialogTitle>Delete {{ removing?.name }}?</DialogTitle>
          <DialogDescription>
            Every VM it is attached to loses access{{ removing?.kind === 'http' ? '' : ' to those repositories on its next git command' }}.
            <template v-if="removing?.kind === 'http'">
              Its stored headers are deleted with it.
            </template>
            <template v-else-if="removing?.kind === 'gitlab'">
              The stored token is deleted here — revoke it on {{ flavorLabel(removing?.flavor) }} too if you no longer need it.
            </template>
            <template v-else-if="removing?.kind === 'github-token'">
              The stored token is deleted here — revoke it on GitHub too if you no longer need it.
            </template>
            <template v-else>
              The app stays installed on GitHub — remove it there too if you want to revoke it
              entirely.
            </template>
          </DialogDescription>
        </DialogHeader>
        <DialogFooter>
          <Button variant="secondary" @click="removing = null">Cancel</Button>
          <Button variant="destructive" :disabled="removeBusy" @click="remove">
            {{ removeBusy ? 'Deleting…' : 'Delete' }}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  </div>
</template>
