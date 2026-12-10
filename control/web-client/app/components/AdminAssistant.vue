<script setup lang="ts">
import { Check, ChevronsUpDown } from '@lucide/vue'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Command, CommandGroup, CommandItem, CommandList } from '@/components/ui/command'
import { Popover, PopoverContent, PopoverTrigger } from '@/components/ui/popover'
import { Skeleton } from '@/components/ui/skeleton'
import { Switch } from '@/components/ui/switch'

type Format = 'openai' | 'anthropic' | 'bedrock'

interface AssistantConfig {
  configured: boolean
  enabled: boolean
  format: Format
  base_url: string
  model: string
  region: string
  key_set: boolean
  sealer_ready: boolean
}

const formats: { id: Format, label: string, baseHint: string, modelHint: string }[] = [
  { id: 'openai', label: 'OpenAI-compatible', baseHint: 'https://api.openai.com/v1', modelHint: 'gpt-5' },
  { id: 'anthropic', label: 'Anthropic', baseHint: 'https://api.anthropic.com', modelHint: 'claude-sonnet-5-5' },
  { id: 'bedrock', label: 'AWS Bedrock', baseHint: 'https://bedrock-runtime.<region>.amazonaws.com', modelHint: 'us.anthropic.claude-sonnet-5-5-v1:0' },
]

const { authFetch } = useAuth()
const assistant = useAssistant()

const cfg = ref<AssistantConfig | null>(null)
const loading = ref(true)
const saving = ref(false)
const testing = ref(false)
const error = ref<string | null>(null)
const status = ref<string | null>(null)

const form = reactive({ enabled: false, format: 'openai' as Format, base_url: '', model: '', region: '', api_key: '' })
const current = computed(() => formats.find(f => f.id === form.format)!)
const live = computed(() => !!cfg.value?.configured && cfg.value.enabled)
const formatOpen = ref(false)

function pickFormat(f: Format) {
  form.format = f
  formatOpen.value = false
}

async function readMessage(res: Response): Promise<string> {
  try {
    const b = await res.json()
    if (typeof b?.message === 'string') return b.message
  }
  catch {
  }
  return `HTTP ${res.status}`
}

function fill(c: AssistantConfig) {
  cfg.value = c
  Object.assign(form, { enabled: c.enabled, format: c.format, base_url: c.base_url, model: c.model, region: c.region, api_key: '' })
}

async function load() {
  loading.value = true
  error.value = null
  try {
    const res = await authFetch('/admin/assistant')
    if (!res.ok) throw new Error(await readMessage(res))
    fill(await res.json())
  }
  catch (e) {
    error.value = e instanceof Error ? e.message : 'Could not load the assistant configuration'
  }
  finally {
    loading.value = false
  }
}
onMounted(load)

async function save() {
  saving.value = true
  error.value = null
  status.value = null
  try {
    const res = await authFetch('/admin/assistant', {
      method: 'PUT',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(form),
    })
    if (!res.ok) throw new Error(await readMessage(res))
    fill(await res.json())
    status.value = 'Saved'
    assistant.refresh()
  }
  catch (e) {
    error.value = e instanceof Error ? e.message : 'Could not save'
  }
  finally {
    saving.value = false
  }
}

async function test() {
  testing.value = true
  error.value = null
  status.value = null
  try {
    const res = await authFetch('/admin/assistant/test', { method: 'POST' })
    if (!res.ok) throw new Error(await readMessage(res))
    const { reply } = await res.json()
    status.value = `The model replied: ${reply || '(empty)'}`
  }
  catch (e) {
    error.value = e instanceof Error ? e.message : 'The test failed'
  }
  finally {
    testing.value = false
  }
}

async function remove() {
  saving.value = true
  error.value = null
  status.value = null
  try {
    const res = await authFetch('/admin/assistant', { method: 'DELETE' })
    if (!res.ok) throw new Error(await readMessage(res))
    await load()
    status.value = 'Removed'
    assistant.refresh()
  }
  catch (e) {
    error.value = e instanceof Error ? e.message : 'Could not remove'
  }
  finally {
    saving.value = false
  }
}
</script>

<template>
  <section class="mt-12">
    <div class="flex flex-wrap items-end justify-between gap-3">
      <div>
        <p class="eyebrow mb-2 text-primary-text">// admin · assistant</p>
        <h2 class="text-xl font-semibold tracking-tight">Assistant</h2>
        <p class="mt-2 max-w-2xl text-sm text-muted-foreground">
          A chat panel in the sidebar that answers with the same tools as the MCP server, acting as
          whoever is signed in. Hidden from everyone until it is enabled here.
        </p>
      </div>
      <Badge v-if="!loading" :variant="live ? 'default' : 'outline'" class="shrink-0">
        {{ live ? 'Enabled' : 'Off' }}
      </Badge>
    </div>

    <Alert v-if="error" variant="destructive" class="mt-6">
      <AlertTitle>Something went wrong</AlertTitle>
      <AlertDescription>{{ error }}</AlertDescription>
    </Alert>

    <div class="mt-6 rounded-lg border border-border p-4 sm:p-6" :aria-busy="loading">
      <div v-if="loading" class="space-y-3" aria-hidden="true">
        <Skeleton class="h-9 w-full max-w-sm" />
        <Skeleton class="h-9 w-full" />
        <Skeleton class="h-9 w-full" />
      </div>

      <form v-else class="space-y-4" @submit.prevent="save">
        <div class="flex items-center justify-between gap-4">
          <Label id="asst-enabled-label" for="asst-enabled">Show the assistant to users</Label>
          <Switch id="asst-enabled" v-model="form.enabled" aria-labelledby="asst-enabled-label" />
        </div>

        <div class="grid gap-4 sm:grid-cols-2">
          <div class="space-y-2">
            <Label for="asst-format">API</Label>
            <Popover v-model:open="formatOpen">
              <PopoverTrigger as-child>
                <Button
                  id="asst-format"
                  type="button"
                  variant="outline"
                  role="combobox"
                  :aria-expanded="formatOpen"
                  class="w-full justify-between font-mono text-xs font-normal"
                >
                  <span class="truncate">{{ current.label }}</span>
                  <ChevronsUpDown class="size-4 shrink-0 opacity-50" aria-hidden="true" />
                </Button>
              </PopoverTrigger>
              <PopoverContent class="w-(--reka-popover-trigger-width) p-0">
                <Command>
                  <CommandList>
                    <CommandGroup>
                      <CommandItem v-for="f in formats" :key="f.id" :value="f.label" class="gap-2" @select="pickFormat(f.id)">
                        <Check class="size-4 shrink-0" :class="f.id === form.format ? 'opacity-100' : 'opacity-0'" aria-hidden="true" />
                        <span class="truncate font-mono text-xs">{{ f.label }}</span>
                      </CommandItem>
                    </CommandGroup>
                  </CommandList>
                </Command>
              </PopoverContent>
            </Popover>
          </div>
          <div class="space-y-2">
            <Label for="asst-model">Model</Label>
            <Input id="asst-model" v-model="form.model" required class="font-mono text-xs" :placeholder="current.modelHint" />
          </div>
        </div>

        <div class="space-y-2">
          <Label for="asst-base">Base URL <span class="text-muted-foreground">(optional)</span></Label>
          <Input id="asst-base" v-model="form.base_url" type="url" class="font-mono text-xs" :placeholder="current.baseHint" />
        </div>

        <div v-if="form.format === 'bedrock'" class="space-y-2">
          <Label for="asst-region">Region <span class="text-muted-foreground">(optional)</span></Label>
          <Input id="asst-region" v-model="form.region" class="font-mono text-xs" placeholder="from the environment, e.g. us-east-1" />
          <p class="text-xs text-muted-foreground">
            Signs with the control server's own AWS credentials (instance role, environment or
            profile). Its role needs <span class="font-mono">bedrock:InvokeModel</span> on this model.
          </p>
        </div>

        <div v-else class="space-y-2">
          <Label for="asst-key">API key</Label>
          <Input
            id="asst-key"
            v-model="form.api_key"
            type="password"
            autocomplete="off"
            class="font-mono text-xs"
            :placeholder="cfg?.key_set ? 'saved — leave blank to keep it' : 'paste a key'"
            :disabled="!cfg?.sealer_ready"
          />
          <p v-if="!cfg?.sealer_ready" class="text-xs text-destructive">
            Set LLM_KEY_ENCRYPTION_KEY on the control server to store a key.
          </p>
        </div>

        <div class="flex flex-wrap items-center gap-2 pt-2">
          <Button type="submit" class="font-mono text-xs" :disabled="saving">
            {{ saving ? 'Saving…' : 'Save' }}
          </Button>
          <Button
            type="button"
            variant="outline"
            class="font-mono text-xs"
            :disabled="testing || !cfg?.configured"
            @click="test"
          >
            {{ testing ? 'Testing…' : 'Test' }}
          </Button>
          <Button
            v-if="cfg?.configured"
            type="button"
            variant="ghost"
            class="font-mono text-xs text-destructive hover:text-destructive"
            :disabled="saving"
            @click="remove"
          >
            Remove
          </Button>
          <p role="status" aria-live="polite" class="min-w-0 truncate font-mono text-xs text-muted-foreground">
            {{ status }}
          </p>
        </div>
      </form>
    </div>
  </section>
</template>
