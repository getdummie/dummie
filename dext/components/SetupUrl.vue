<script setup lang="ts">
import { ref, useId } from 'vue'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { checkBase, normalizeBase } from '@/lib/api'
import { settings } from '@/lib/settings'

const emit = defineEmits<{ done: [] }>()
const uid = useId()

const raw = ref('')
const checking = ref(false)
const error = ref<string | null>(null)

async function save() {
  error.value = null
  checking.value = true
  try {
    const origin = normalizeBase(raw.value)
    await checkBase(origin)
    settings.base = origin
    emit('done')
  }
  catch (e) {
    error.value = e instanceof Error ? e.message : 'That URL did not work'
  }
  finally {
    checking.value = false
  }
}
</script>

<template>
  <form class="mx-auto flex w-full max-w-sm flex-1 flex-col justify-center gap-4 px-6" @submit.prevent="save">
    <div>
      <p class="eyebrow text-muted-foreground">dummie</p>
      <h1 class="mt-2 text-lg font-semibold">Connect to your dummie</h1>
      <p class="mt-1 text-sm text-muted-foreground">The address you open the dummie console at.</p>
    </div>
    <div class="space-y-2">
      <Label :for="`${uid}-url`">Dummie URL</Label>
      <Input :id="`${uid}-url`" v-model="raw" type="text" inputmode="url" autocomplete="url" placeholder="https://dummie.example.com" required autofocus />
    </div>
    <p v-if="error" class="font-mono text-xs text-destructive" role="alert">{{ error }}</p>
    <Button type="submit" :disabled="checking || !raw.trim()">
      {{ checking ? 'Checking…' : 'Continue' }}
    </Button>
  </form>
</template>
