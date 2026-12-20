<script setup lang="ts">
import { ResizableHandle, ResizablePanel, ResizablePanelGroup } from '@/components/ui/resizable'
import { Tabs, TabsList, TabsTrigger } from '@/components/ui/tabs'
import AgentChanges from '@/components/agent/AgentChanges.vue'
import AgentFilesPanel from '@/components/agent/AgentFilesPanel.vue'
import AgentTransfer from '@/components/agent/AgentTransfer.vue'

defineProps<{ active: boolean }>()
const ws = useInjectedAgentWorkspace()
const toolbarId = useId()

const tab = ref<'file' | 'changes'>('file')
const dir = ref('')
const isRepo = computed(() => !!ws.diff?.repo && ws.diff.cwd === dir.value)
const changeCount = computed(() => (isRepo.value ? (ws.diff?.patch.match(/^diff --git /gm) ?? []).length : 0))
const selected = computed(() => ws.openedFile && `${ws.openedFile.cwd.replace(/\/$/, '')}/${ws.openedFile.path}`)
const fileName = computed(() => ws.openedFile?.path.split('/').pop() || 'file')

function onNavigated(path: string) {
  dir.value = path
  ws.browseCwd(path)
}

watch(isRepo, (repo) => {
  if (!repo) tab.value = 'file'
})
watch(() => ws.openedFile, (f) => {
  if (f) tab.value = 'file'
})
</script>

<template>
  <div class="flex min-h-0 flex-1 flex-col">
    <div :id="toolbarId" />
    <ResizablePanelGroup direction="horizontal" auto-save-id="workspace-files" class="min-h-0 flex-1">
      <ResizablePanel as="aside" :default-size="35" :min-size="15" :max-size="75" class="flex min-h-0 flex-col" aria-label="files">
        <AgentTransfer
          :initial-path="ws.activeCwd || ws.hello?.cwd || ws.hello?.home || ''"
          :connected="ws.phase === 'open'"
          :active="active"
          :list="ws.sock.list"
          :upload="ws.sock.upload"
          :read-raw="ws.sock.readRaw"
          :remove="ws.sock.remove"
          :selected="selected || undefined"
          :toolbar-to="`#${toolbarId}`"
          @navigated="onNavigated"
          @open-file="ws.openFile"
        />
      </ResizablePanel>

      <ResizableHandle with-handle />

      <ResizablePanel :default-size="65" :min-size="25" class="flex min-h-0 min-w-0 flex-col">
        <Tabs v-if="isRepo" v-model="tab" class="border-b border-border px-3 py-1.5">
          <TabsList class="h-7 max-w-full">
            <TabsTrigger value="file" class="h-6 min-w-0 font-mono text-xs">
              <span class="truncate">{{ fileName }}</span>
            </TabsTrigger>
            <TabsTrigger value="changes" class="h-6 font-mono text-xs">changes · {{ changeCount }}</TabsTrigger>
          </TabsList>
        </Tabs>
        <div v-show="tab === 'file'" class="flex min-h-0 flex-1 flex-col">
          <AgentFilesPanel hint="Pick a file in the list to open it here." />
        </div>
        <div v-if="isRepo" v-show="tab === 'changes'" class="flex min-h-0 flex-1 flex-col">
          <AgentChanges
            changes-only
            :diff="ws.diff"
            :read-file="ws.sock.readFile"
            :write-file="ws.sock.writeFile"
            @edited="ws.onEdited"
            @open-file="ws.openFile"
          />
        </div>
      </ResizablePanel>
    </ResizablePanelGroup>
  </div>
</template>
