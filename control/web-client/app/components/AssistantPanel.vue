<script setup lang="ts">
import { Bot, Check, ChevronsUpDown, Pencil, Plus, SendHorizontal, Square, Trash2, X } from '@lucide/vue'
import { Button } from '@/components/ui/button'
import { Command, CommandEmpty, CommandGroup, CommandInput, CommandItem, CommandList } from '@/components/ui/command'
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
import { Popover, PopoverContent, PopoverTrigger } from '@/components/ui/popover'
import { Textarea } from '@/components/ui/textarea'
import AgentThread from '@/components/agent/AgentThread.vue'
import { emptyChat, piChat, settle, type ChatState } from '@/lib/agentChat'

interface Conversation {
  id: string
  title: string
  updated_at: string
}

const { open, conversationId } = useAssistant()
const { expanded } = useSidebar()
const { authFetch } = useAuth()
const route = useRoute()

const conversations = ref<Conversation[]>([])
const chat = ref<ChatState>(emptyChat())
const error = ref<string | null>(null)
const sending = ref(false)
const text = ref('')
let abort: AbortController | null = null

const current = computed(() => conversations.value.find(c => c.id === conversationId.value) ?? null)
const title = computed(() => current.value?.title || 'New chat')

async function readMessage(res: Response): Promise<string> {
  try {
    const b = await res.json()
    if (typeof b?.message === 'string') return b.message
  }
  catch {
  }
  return `HTTP ${res.status}`
}

async function loadList() {
  const res = await authFetch('/assistant/conversations')
  if (res.ok) conversations.value = (await res.json()).items ?? []
}

async function select(id: string) {
  if (sending.value) return
  pickerOpen.value = false
  error.value = null
  conversationId.value = id
  const res = await authFetch(`/assistant/conversations/${id}`)
  if (!res.ok) {
    if (res.status === 404) newChat()
    else error.value = await readMessage(res)
    return
  }
  const data = await res.json()
  chat.value = piChat.fromHistory(data.messages ?? [], false)
}

function newChat() {
  if (sending.value) return
  pickerOpen.value = false
  conversationId.value = null
  chat.value = emptyChat()
  error.value = null
}

async function ensureConversation(): Promise<string | null> {
  if (conversationId.value) return conversationId.value
  const res = await authFetch('/assistant/conversations', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: '{}',
  })
  if (!res.ok) {
    error.value = await readMessage(res)
    return null
  }
  const conv: Conversation = await res.json()
  conversations.value.unshift(conv)
  conversationId.value = conv.id
  return conv.id
}

async function send() {
  const prompt = text.value.trim()
  if (!prompt || sending.value) return
  error.value = null
  sending.value = true
  try {
    const id = await ensureConversation()
    if (!id) return
    text.value = ''
    abort = new AbortController()
    const res = await authFetch(`/assistant/conversations/${id}/messages`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ text: prompt, page: { path: route.path, title: document.title } }),
      signal: abort.signal,
    })
    if (!res.ok || !res.body) {
      text.value = prompt
      error.value = await readMessage(res)
      return
    }
    const reader = res.body.pipeThrough(new TextDecoderStream()).getReader()
    let buf = ''
    for (;;) {
      const { value, done } = await reader.read()
      if (done) break
      buf += value
      let cut = buf.indexOf('\n\n')
      while (cut >= 0) {
        const frame = buf.slice(0, cut)
        buf = buf.slice(cut + 2)
        for (const line of frame.split('\n')) {
          if (line.startsWith('data: ')) piChat.applyEvent(chat.value, JSON.parse(line.slice(6)))
        }
        cut = buf.indexOf('\n\n')
      }
    }
  }
  catch (e) {
    if (!(e instanceof DOMException && e.name === 'AbortError')) {
      error.value = e instanceof Error ? e.message : 'The assistant stopped unexpectedly'
    }
  }
  finally {
    settle(chat.value)
    chat.value.busy = false
    sending.value = false
    abort = null
    loadList()
  }
}

function stop() {
  abort?.abort()
}

function onKeydown(e: KeyboardEvent) {
  if (e.key === 'Enter' && !e.shiftKey && !e.isComposing) {
    e.preventDefault()
    send()
  }
}

const pickerOpen = ref(false)

const renaming = ref(false)
const newTitle = ref('')

function startRename() {
  if (!current.value) return
  newTitle.value = current.value.title
  renaming.value = true
}

async function saveRename() {
  const t = newTitle.value.trim()
  renaming.value = false
  if (!current.value || !t || t === current.value.title) return
  const res = await authFetch(`/assistant/conversations/${current.value.id}`, {
    method: 'PATCH',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ title: t }),
  })
  if (!res.ok) {
    error.value = await readMessage(res)
    return
  }
  const updated: Conversation = await res.json()
  conversations.value = conversations.value.map(c => (c.id === updated.id ? updated : c))
}

const confirmDelete = ref(false)

async function remove() {
  if (!current.value) return
  const res = await authFetch(`/assistant/conversations/${current.value.id}`, { method: 'DELETE' })
  confirmDelete.value = false
  if (!res.ok) {
    error.value = await readMessage(res)
    return
  }
  conversations.value = conversations.value.filter(c => c.id !== conversationId.value)
  newChat()
}

onMounted(async () => {
  await loadList()
  if (conversationId.value) await select(conversationId.value)
})

onBeforeUnmount(() => abort?.abort())
</script>

<template>
  <aside
    aria-label="Assistant"
    class="fixed inset-y-0 left-0 z-50 flex w-full flex-col border-r border-border/80 bg-background shadow-xl md:w-[26rem] lg:z-40 lg:shadow-none"
    :class="expanded ? 'md:left-56' : 'md:left-12'"
  >
    <header class="flex h-14 shrink-0 items-center gap-1 border-b border-border/80 px-2">
      <form v-if="renaming" class="min-w-0 flex-1" @submit.prevent="saveRename">
        <Input
          v-model="newTitle"
          aria-label="Conversation title"
          maxlength="200"
          class="h-8 text-sm"
          autofocus
          @blur="saveRename"
          @keydown.esc="renaming = false"
        />
      </form>

      <Popover v-else v-model:open="pickerOpen">
        <PopoverTrigger as-child>
          <Button
            variant="ghost"
            role="combobox"
            :aria-expanded="pickerOpen"
            class="h-8 min-w-0 flex-1 justify-between gap-2 px-2 text-sm font-medium"
          >
            <span class="truncate">{{ title }}</span>
            <ChevronsUpDown class="size-4 shrink-0 opacity-50" aria-hidden="true" />
          </Button>
        </PopoverTrigger>
        <PopoverContent align="start" class="w-80 p-0">
          <Command>
            <CommandInput placeholder="Search conversations…" />
            <CommandList>
              <CommandEmpty>No conversations match.</CommandEmpty>
              <CommandGroup>
                <CommandItem value="new chat" class="gap-2" @select="newChat">
                  <Plus class="size-4 shrink-0" aria-hidden="true" />
                  <span class="text-xs">New chat</span>
                </CommandItem>
                <CommandItem
                  v-for="c in conversations"
                  :key="c.id"
                  :value="`${c.title} ${c.id}`"
                  class="gap-2"
                  @select="select(c.id)"
                >
                  <Check class="size-4 shrink-0" :class="c.id === conversationId ? 'opacity-100' : 'opacity-0'" aria-hidden="true" />
                  <span class="truncate text-xs">{{ c.title || 'Untitled' }}</span>
                </CommandItem>
              </CommandGroup>
            </CommandList>
          </Command>
        </PopoverContent>
      </Popover>

      <Button variant="ghost" size="icon" class="size-8" aria-label="New chat" :disabled="sending" @click="newChat">
        <Plus class="size-4" aria-hidden="true" />
      </Button>
      <Button variant="ghost" size="icon" class="size-8" aria-label="Rename conversation" :disabled="!current" @click="startRename">
        <Pencil class="size-4" aria-hidden="true" />
      </Button>
      <Button
        variant="ghost"
        size="icon"
        class="size-8 text-destructive hover:text-destructive"
        aria-label="Delete conversation"
        :disabled="!current || sending"
        @click="confirmDelete = true"
      >
        <Trash2 class="size-4" aria-hidden="true" />
      </Button>
      <Button variant="ghost" size="icon" class="size-8" aria-label="Close assistant" @click="open = false">
        <X class="size-4" aria-hidden="true" />
      </Button>
    </header>

    <div v-if="!chat.messages.length" class="flex flex-1 flex-col items-center justify-center gap-2 px-8 text-center">
      <Bot class="size-6 text-muted-foreground" aria-hidden="true" />
      <p class="text-sm text-muted-foreground">
        Ask about your VMs, destinations, recipes or integrations. It acts as you, so it can change things too.
      </p>
    </div>
    <AgentThread v-else :chat="chat" />

    <div class="shrink-0 border-t border-border/80 p-3">
      <p v-if="error" role="alert" class="mb-2 font-mono text-xs text-destructive">{{ error }}</p>
      <form class="flex items-end gap-2" @submit.prevent="send">
        <Textarea
          v-model="text"
          rows="1"
          aria-label="Message the assistant"
          placeholder="Ask anything…"
          class="max-h-40 min-h-9 resize-none text-sm"
          :disabled="sending"
          @keydown="onKeydown"
        />
        <Button
          v-if="sending"
          type="button"
          size="icon"
          variant="outline"
          class="shrink-0"
          aria-label="Stop"
          @click="stop"
        >
          <Square class="size-4" aria-hidden="true" />
        </Button>
        <Button v-else type="submit" size="icon" class="shrink-0" aria-label="Send" :disabled="!text.trim()">
          <SendHorizontal class="size-4" aria-hidden="true" />
        </Button>
      </form>
    </div>

    <Dialog v-model:open="confirmDelete">
      <DialogContent>
        <DialogHeader>
          <DialogTitle>Delete conversation</DialogTitle>
          <DialogDescription>
            Permanently remove <span class="text-foreground">{{ title }}</span> and its messages. This cannot be undone.
          </DialogDescription>
        </DialogHeader>
        <DialogFooter>
          <DialogClose as-child>
            <Button type="button" variant="outline" class="font-mono text-xs">Cancel</Button>
          </DialogClose>
          <Button variant="destructive" class="font-mono text-xs" @click="remove">Delete</Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  </aside>
</template>
