<script setup lang="ts">
import { computed, nextTick, ref, useTemplateRef, watch } from 'vue'
import { Check, ChevronRight, Copy, Globe, LoaderCircle, TriangleAlert } from '@lucide/vue'
import { browser } from 'wxt/browser'
import { Button } from '@/components/ui/button'
import AgentMarkdown from '@/components/AgentMarkdown.vue'
import { blocks, toolSummary, userImages, userText, type ChatMessage, type ChatState } from '@/lib/agentChat'
import { splitContext } from '@/lib/context'

const props = defineProps<{ chat: ChatState }>()

const scroller = useTemplateRef<HTMLElement>('scroller')
const pinned = ref(true)

function onScroll() {
  const el = scroller.value
  if (el) pinned.value = el.scrollHeight - el.scrollTop - el.clientHeight < 80
}

function user(m: ChatMessage) {
  return splitContext(userText(m))
}

function openPage(url: string) {
  if (/^https?:/.test(url)) void browser.tabs.create({ url })
}

// Each response ends at its last assistant message, which carries the copy button.
const responseEnds = computed(() => {
  const ends = new Map<number, string>()
  const msgs = props.chat.messages
  let last = -1
  let parts: string[] = []
  const close = (done: boolean) => {
    const text = parts.join('\n\n').trim()
    if (last >= 0 && text && done) ends.set(last, text)
    last = -1
    parts = []
  }
  msgs.forEach((m, i) => {
    if (m.role === 'user') close(true)
    if (m.role !== 'assistant') return
    last = i
    for (const b of blocks(m.content)) if (b.type === 'text' && b.text.trim()) parts.push(b.text.trim())
  })
  const tail = msgs[msgs.length - 1]
  close(!props.chat.busy && tail?.stopReason !== 'pending')
  return ends
})

const copied = ref<number | null>(null)
let copiedTimer: ReturnType<typeof setTimeout> | undefined

async function copyResponse(i: number) {
  try {
    await navigator.clipboard.writeText(responseEnds.value.get(i) ?? '')
    copied.value = i
    clearTimeout(copiedTimer)
    copiedTimer = setTimeout(() => (copied.value = null), 1500)
  }
  catch {
  }
}

watch(() => props.chat, async () => {
  await nextTick()
  if (pinned.value) scroller.value?.scrollTo({ top: scroller.value.scrollHeight })
}, { deep: true })

function resultText(id: string): string {
  const r = props.chat.results[id]
  if (!r) return ''
  return r.content.filter(b => b.type === 'text').map(b => (b as { text: string }).text).join('\n')
}

function resultImages(id: string) {
  return (props.chat.results[id]?.content ?? []).filter(b => b.type === 'image') as { type: 'image', data: string, mimeType: string }[]
}

function argsJSON(b: { arguments?: Record<string, unknown>, partialArgs?: string }): string {
  return b.arguments ? JSON.stringify(b.arguments, null, 2) : (b.partialArgs ?? '')
}
</script>

<template>
  <div ref="scroller" class="min-h-0 flex-1 overflow-y-auto" @scroll.passive="onScroll">
    <ol class="flex flex-col gap-5 px-3 py-4">
      <li v-for="(m, i) in chat.messages" :key="i">
        <div v-if="m.role === 'user'" class="ml-auto flex w-fit max-w-[90%] flex-col items-end gap-1">
          <div class="w-fit max-w-full rounded-lg bg-muted px-3 py-2 text-sm">
            <div v-if="userImages(m).length" class="mb-2 flex flex-wrap gap-2">
              <img
                v-for="(img, j) in userImages(m)"
                :key="j"
                :src="`data:${img.mimeType};base64,${img.data}`"
                alt="attached image"
                class="max-h-40 rounded border border-border"
              >
            </div>
            <p class="whitespace-pre-wrap break-words">{{ user(m).text }}</p>
          </div>
          <button
            v-if="user(m).page"
            type="button"
            :title="user(m).page!.url"
            class="flex max-w-full items-center gap-1 text-xs text-muted-foreground hover:text-foreground"
            @click="openPage(user(m).page!.url)"
          >
            <Globe class="size-3 shrink-0" aria-hidden="true" />
            <span class="truncate">on {{ user(m).page!.title || user(m).page!.url }}</span>
          </button>
        </div>

        <div v-else-if="m.role === 'assistant'" class="flex flex-col gap-3 text-sm">
          <template v-for="(b, j) in blocks(m.content)" :key="j">
            <AgentMarkdown v-if="b.type === 'text'" :source="b.text" :streaming="m.stopReason === 'pending'" />

            <details v-else-if="b.type === 'thinking' && b.thinking" class="group text-muted-foreground">
              <summary class="flex cursor-pointer list-none items-center gap-1 font-mono text-xs">
                <ChevronRight class="size-3.5 transition-transform group-open:rotate-90" aria-hidden="true" />
                thinking
              </summary>
              <p class="mt-2 whitespace-pre-wrap border-l border-border pl-3 text-xs">{{ b.thinking }}</p>
            </details>

            <details v-else-if="b.type === 'toolCall'" class="group rounded-md border border-border">
              <summary class="flex cursor-pointer list-none items-center gap-2 px-3 py-2 font-mono text-xs">
                <ChevronRight class="size-3.5 shrink-0 transition-transform group-open:rotate-90" aria-hidden="true" />
                <span class="shrink-0 font-semibold">{{ b.name }}</span>
                <span class="truncate text-muted-foreground">{{ toolSummary(b) }}</span>
                <LoaderCircle
                  v-if="chat.results[b.id]?.running || (!chat.results[b.id] && m.stopReason === 'pending')"
                  class="ml-auto size-3.5 shrink-0 animate-spin text-muted-foreground"
                  aria-label="running"
                />
                <TriangleAlert
                  v-else-if="chat.results[b.id]?.isError"
                  class="ml-auto size-3.5 shrink-0 text-destructive"
                  aria-label="failed"
                />
              </summary>
              <div class="border-t border-border">
                <pre class="max-h-48 overflow-auto px-3 py-2 font-mono text-xs text-muted-foreground">{{ argsJSON(b) }}</pre>
                <img
                  v-for="(img, k) in resultImages(b.id)"
                  :key="k"
                  :src="`data:${img.mimeType};base64,${img.data}`"
                  alt="tool result"
                  class="border-t border-border"
                >
                <pre
                  v-if="resultText(b.id)"
                  class="max-h-80 overflow-auto border-t border-border px-3 py-2 font-mono text-xs"
                  :class="chat.results[b.id]?.isError && 'text-destructive'"
                >{{ resultText(b.id) }}</pre>
              </div>
            </details>
          </template>

          <p v-if="m.stopReason === 'error' || m.stopReason === 'aborted'" class="font-mono text-xs text-destructive">
            {{ m.stopReason === 'aborted' ? 'stopped' : (m.errorMessage || 'the model returned an error') }}
          </p>

          <Button
            v-if="responseEnds.has(i)"
            variant="ghost"
            size="icon"
            class="-ml-1.5 size-7 text-muted-foreground"
            :aria-label="copied === i ? 'copied' : 'copy the response as markdown'"
            @click="copyResponse(i)"
          >
            <component :is="copied === i ? Check : Copy" class="size-3.5" aria-hidden="true" />
          </Button>
        </div>

        <div v-else-if="m.role === 'bashExecution'" class="rounded-md border border-border font-mono text-xs">
          <p class="border-b border-border px-3 py-2">$ {{ m.command }}</p>
          <pre class="max-h-80 overflow-auto px-3 py-2">{{ m.output }}</pre>
        </div>

        <div v-else-if="m.summary" class="border-l-2 border-border pl-3 text-xs text-muted-foreground">
          <p class="eyebrow mb-1">{{ m.role === 'compactionSummary' ? 'compacted' : 'summary' }}</p>
          <AgentMarkdown :source="m.summary" />
        </div>
      </li>

      <li v-if="chat.retry" class="font-mono text-xs text-muted-foreground" role="status">{{ chat.retry }}</li>
      <li v-if="chat.busy" class="flex items-center gap-2 font-mono text-xs text-muted-foreground" role="status">
        <LoaderCircle class="size-3.5 animate-spin" aria-hidden="true" />
        working
      </li>
    </ol>
  </div>
</template>
