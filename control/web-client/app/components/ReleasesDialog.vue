<script setup lang="ts">
import { Download, ExternalLink, Loader2 } from '@lucide/vue'
import AgentMarkdown from '@/components/agent/AgentMarkdown.vue'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '@/components/ui/dialog'

const { currentVersion, update, releases, loaded, loading, error, open, updatePending, load, dismissUpdate } = useReleases()

const normalize = (v: string) => v.trim().replace(/^v/i, '')

function changelog(markdown: string, releaseUrl: string): string {
  const repo = releaseUrl.includes('/releases/') ? releaseUrl.split('/releases/')[0] : ''
  return markdown.replace(/\b([0-9a-f]{40})\b/g, (sha) => {
    const short = `\`${sha.slice(0, 7)}\``
    return repo ? `[${short}](${repo}/commit/${sha})` : short
  })
}

function formatDate(s: string): string {
  const d = new Date(s)
  if (Number.isNaN(d.getTime())) return ''
  return d.toLocaleDateString('en-US', { month: 'short', day: 'numeric', year: 'numeric', timeZone: 'UTC' })
}

watch(open, (v) => {
  if (v) load()
})
</script>

<template>
  <Dialog v-model:open="open">
    <DialogContent class="flex max-h-[85vh] flex-col gap-0 p-0 sm:max-w-2xl">
      <DialogHeader class="border-b border-border/80 px-6 py-4 text-left">
        <DialogTitle class="font-mono text-sm">What's new</DialogTitle>
        <DialogDescription class="text-xs">
          Release notes.
          <template v-if="currentVersion">
            This instance is running <span class="font-mono">{{ currentVersion }}</span>.
          </template>
        </DialogDescription>
      </DialogHeader>

      <div
        v-if="update && updatePending"
        class="flex flex-col gap-3 border-b border-border/80 bg-muted/40 px-6 py-4 sm:flex-row sm:items-center"
      >
        <div class="min-w-0 flex-1">
          <p class="text-sm font-medium">dummie {{ update.version }} is available</p>
          <p class="text-xs text-muted-foreground">You're on {{ currentVersion }}. Here's what changed since then.</p>
        </div>
        <div class="flex shrink-0 items-center gap-2">
          <Button variant="ghost" size="sm" @click="dismissUpdate">Dismiss</Button>
          <Button size="sm" as-child>
            <a :href="update.url" target="_blank" rel="noopener noreferrer">
              <Download aria-hidden="true" />
              Download
            </a>
          </Button>
        </div>
      </div>

      <div class="min-h-0 flex-1 overflow-y-auto px-6 py-4">
        <div v-if="loading && !loaded" class="flex justify-center py-10">
          <Loader2 class="size-5 animate-spin text-muted-foreground" aria-label="Loading" />
        </div>

        <div v-else-if="error && !loaded" class="py-10 text-center text-sm text-muted-foreground">
          Couldn't load releases.
          <button type="button" class="font-medium underline underline-offset-2 hover:text-foreground" @click="load">
            Retry
          </button>
        </div>

        <p v-else-if="!releases.length" class="py-10 text-center text-sm text-muted-foreground">
          No releases found.
        </p>

        <div v-else class="divide-y divide-border/80">
          <article v-for="r in releases" :key="r.version" class="py-5 first:pt-0 last:pb-0">
            <div class="flex flex-wrap items-center gap-2">
              <a
                :href="r.url"
                target="_blank"
                rel="noopener noreferrer"
                class="group inline-flex items-center gap-1 font-mono text-sm font-semibold hover:underline"
              >
                {{ r.version }}
                <ExternalLink class="size-3.5 text-muted-foreground opacity-0 transition-opacity group-hover:opacity-100" aria-hidden="true" />
              </a>
              <Badge v-if="currentVersion && normalize(r.version) === normalize(currentVersion)" variant="secondary">
                Installed
              </Badge>
              <span class="ml-auto text-xs text-muted-foreground">{{ formatDate(r.date) }}</span>
            </div>
            <AgentMarkdown
              v-if="r.changelog"
              :source="changelog(r.changelog, r.url)"
              class="mt-2 text-sm text-muted-foreground"
            />
          </article>
        </div>
      </div>
    </DialogContent>
  </Dialog>
</template>
