<script setup lang="ts">
import { Check, Copy } from '@lucide/vue'
import { Button } from '@/components/ui/button'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'

const url = `${window.location.origin}/mcp`

const harnesses = [
  {
    id: 'claude',
    label: 'Claude Code',
    hint: 'Run once in a terminal.',
    snippet: `claude mcp add --transport http dummie ${url} \\
  --header "Authorization: Bearer dpat_..."`,
  },
  {
    id: 'codex',
    label: 'Codex',
    hint: 'Add to ~/.codex/config.toml and export DUMMIE_TOKEN=dpat_... in your shell.',
    snippet: `[mcp_servers.dummie]
url = "${url}"
bearer_token_env_var = "DUMMIE_TOKEN"`,
  },
  {
    id: 'antigravity',
    label: 'Antigravity',
    hint: 'Add to mcp_config.json, via Manage MCP Servers → View raw config.',
    snippet: JSON.stringify({
      mcpServers: {
        dummie: { serverUrl: url, headers: { Authorization: 'Bearer dpat_...' } },
      },
    }, null, 2),
  },
  {
    id: 'pi',
    label: 'Pi',
    hint: 'Run once in a terminal and export DUMMIE_TOKEN=dpat_... in your shell. Run /reload in an open session.',
    snippet: `pi mcp add dummie --url ${url} \\
  --bearer-token-env-var DUMMIE_TOKEN`,
  },
  {
    id: 'json',
    label: 'JSON',
    hint: 'For Cursor and other harnesses that take an mcpServers file.',
    snippet: JSON.stringify({
      mcpServers: {
        dummie: { url, headers: { Authorization: 'Bearer dpat_...' } },
      },
    }, null, 2),
  },
]

const active = ref(harnesses[0]!.id)
const copied = ref<string | null>(null)

async function copy(id: string, text: string) {
  try {
    await navigator.clipboard.writeText(text)
    copied.value = id
    setTimeout(() => (copied.value = null), 2000)
  }
  catch {
    copied.value = null
  }
}
</script>

<template>
  <section aria-labelledby="mcp-heading" class="rounded-lg border border-border p-4 sm:p-6">
    <h2 id="mcp-heading" class="text-sm font-semibold">MCP Server</h2>
    <p class="mt-1 max-w-prose text-sm text-muted-foreground">
      Use the API from your agent at
      <span class="font-mono break-all text-foreground">{{ url }}</span>, authenticated with a token
      from above.
    </p>

    <Tabs v-model="active" class="mt-4">
      <TabsList class="w-full justify-start overflow-x-auto sm:w-auto">
        <TabsTrigger v-for="h in harnesses" :key="h.id" :value="h.id" class="font-mono text-xs">
          {{ h.label }}
        </TabsTrigger>
      </TabsList>
      <TabsContent v-for="h in harnesses" :key="h.id" :value="h.id" class="mt-3 min-w-0 space-y-2">
        <p class="text-xs text-muted-foreground">{{ h.hint }}</p>
        <div class="relative min-w-0">
          <pre
            class="max-w-full overflow-x-auto rounded-md border border-border bg-muted/40 p-3 pr-12 font-mono text-xs"
            tabindex="0"
            role="region"
            :aria-label="`${h.label} configuration`"
          >{{ h.snippet }}</pre>
          <Button
            variant="ghost"
            size="icon"
            class="absolute top-1.5 right-1.5 size-8"
            :aria-label="copied === h.id ? 'Copied' : `Copy ${h.label} configuration`"
            @click="copy(h.id, h.snippet)"
          >
            <component :is="copied === h.id ? Check : Copy" class="size-4" aria-hidden="true" />
          </Button>
        </div>
        <p role="status" aria-live="polite" class="sr-only">
          {{ copied === h.id ? `${h.label} configuration copied to clipboard` : '' }}
        </p>
      </TabsContent>
    </Tabs>
  </section>
</template>
