<script setup lang="ts">
import AgentChatPanel from '@/components/agent/AgentChatPanel.vue'
import VmDestinations from '@/components/VmDestinations.vue'
import WorkspaceConsole from '@/components/workspace/WorkspaceConsole.vue'
import WorkspaceDesktop from '@/components/workspace/WorkspaceDesktop.vue'
import WorkspaceFiles from '@/components/workspace/WorkspaceFiles.vue'
import WorkspaceMetrics from '@/components/workspace/WorkspaceMetrics.vue'
import type { PanelType } from '@/lib/workspace'

defineProps<{ panel: PanelType, vmId: string, active: boolean }>()
</script>

<template>
  <AgentChatPanel v-if="panel === 'chat'" />
  <WorkspaceConsole v-else-if="panel === 'console'" :vm-id="vmId" />
  <WorkspaceDesktop v-else-if="panel === 'desktop'" :vm-id="vmId" />
  <WorkspaceMetrics v-else-if="panel === 'metrics'" :active="active" />
  <WorkspaceFiles v-else-if="panel === 'files'" :active="active" />
  <div v-else-if="panel === 'network'" class="min-h-0 flex-1 overflow-y-auto p-2">
    <VmDestinations :vm-id="vmId" />
  </div>
</template>
