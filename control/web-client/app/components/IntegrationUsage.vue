<script setup lang="ts">
import { Check, Copy } from '@lucide/vue'
import { Button } from '@/components/ui/button'

const props = defineProps<{
  host: string
  repo?: string
  scheme?: string
  gitlab?: boolean
  upstream?: string
}>()

const scheme = computed(() => props.scheme || 'https')
const repo = computed(() => props.repo || (props.gitlab ? '<group>/<project>' : '<owner>/<repo>'))

const cloneCmd = computed(() => `git clone ${scheme.value}://${props.host}/${repo.value}.git`)
const upstreamURL = computed(() => {
  if (!props.gitlab) return new URL('https://github.com')
  try {
    return props.upstream ? new URL(props.upstream) : null
  }
  catch {
    return null
  }
})
const gitConfig = computed(() => {
  const u = upstreamURL.value
  if (!u) return ''
  return [
    `[url "${scheme.value}://${props.host}/"]`,
    `    insteadOf = ${u.origin}${u.pathname.replace(/\/+$/, '')}/`,
    `    insteadOf = git@${u.hostname}:`,
    `    insteadOf = ssh://git@${u.hostname}/`,
  ].join('\n')
})
const ghCmd = computed(() => `export GH_HOST=${props.host}\nexport GH_ENTERPRISE_TOKEN=unused`)

const copied = ref<string | null>(null)

async function copy(key: string, value: string) {
  try {
    await navigator.clipboard.writeText(value)
    copied.value = key
    setTimeout(() => {
      if (copied.value === key) copied.value = null
    }, 2000)
  }
  catch {
  }
}
</script>

<template>
  <div class="space-y-3">
    <div v-if="gitConfig">
      <div class="flex items-center justify-between gap-2">
        <p class="text-xs text-muted-foreground">
          Add to <span class="font-mono">~/.gitconfig</span> in the VM, then use {{ upstreamURL?.hostname }} URLs as usual
        </p>
        <Button variant="ghost" size="sm" aria-label="Copy the git config" @click="copy('gitconfig', gitConfig)">
          <component :is="copied === 'gitconfig' ? Check : Copy" class="size-3.5" aria-hidden="true" />
          {{ copied === 'gitconfig' ? 'Copied' : 'Copy' }}
        </Button>
      </div>
      <pre class="mt-1 overflow-x-auto rounded-md bg-muted px-3 py-2 font-mono text-xs">{{ gitConfig }}</pre>
    </div>

    <div v-else>
      <div class="flex items-center justify-between gap-2">
        <p class="text-xs text-muted-foreground">Clone from inside the VM</p>
        <Button variant="ghost" size="sm" aria-label="Copy the clone command" @click="copy('clone', cloneCmd)">
          <component :is="copied === 'clone' ? Check : Copy" class="size-3.5" aria-hidden="true" />
          {{ copied === 'clone' ? 'Copied' : 'Copy' }}
        </Button>
      </div>
      <pre class="mt-1 overflow-x-auto rounded-md bg-muted px-3 py-2 font-mono text-xs">{{ cloneCmd }}</pre>
    </div>

    <div v-if="!gitlab">
      <div class="flex items-center justify-between gap-2">
        <p class="text-xs text-muted-foreground">For the <span class="font-mono">gh</span> CLI</p>
        <Button variant="ghost" size="sm" aria-label="Copy the gh environment" @click="copy('gh', ghCmd)">
          <component :is="copied === 'gh' ? Check : Copy" class="size-3.5" aria-hidden="true" />
          {{ copied === 'gh' ? 'Copied' : 'Copy' }}
        </Button>
      </div>
      <pre class="mt-1 overflow-x-auto rounded-md bg-muted px-3 py-2 font-mono text-xs">{{ ghCmd }}</pre>
    </div>
  </div>
</template>
