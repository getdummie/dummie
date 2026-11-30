<script setup lang="ts">
import { Plus, Trash2 } from '@lucide/vue'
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
import { NativeSelect, NativeSelectOption } from '@/components/ui/native-select'
import { TableCell, TableRow } from '@/components/ui/table'
import type { DataTableColumn } from '@/lib/table'

const columns: DataTableColumn[] = [
  { key: 'username', label: 'Username' },
  { key: 'email', label: 'Email' },
  { key: 'name', label: 'Name' },
  { key: 'role', label: 'Role' },
  { key: 'vcpu', label: 'vCPU' },
  { key: 'ram', label: 'RAM (GiB)' },
  { key: 'disk', label: 'Disk (GiB)' },
  { key: 'created', label: 'Created' },
  { key: 'actions', label: 'Actions', align: 'right', class: 'sticky right-0 bg-[color-mix(in_oklab,var(--muted)_40%,var(--background))] shadow-[inset_1px_0_0_var(--border)]' },
]

const stickyCell = 'sticky right-0 bg-background shadow-[inset_1px_0_0_var(--border)] transition-colors [tr:hover>&]:bg-[color-mix(in_oklab,var(--muted)_50%,var(--background))]'

definePageMeta({ middleware: ['auth', 'admin'] })
useHead({ title: 'dummie — admin · users' })

interface AdminUser {
  id: string
  username: string
  email: string
  first_name: string
  last_name: string
  user_type: string
  vcpu_limit: number
  memory_limit_mib: number
  disk_limit_mib: number
  vcpu_used: number
  memory_used_mib: number
  disk_used_mib: number
  created_at: string
}

const { authFetch, user: currentUser } = useAuth()

const items = ref<AdminUser[]>([])
const total = ref(0)
const limit = ref(20)
const offset = ref(0)
const loading = ref(true)
const error = ref<string | null>(null)

async function readMessage(res: Response): Promise<string | null> {
  try {
    const b = await res.json()
    return typeof b?.message === 'string' ? b.message : null
  }
  catch {
    return null
  }
}

function gib(mib: number) {
  return String(Number((mib / 1024).toFixed(2)))
}

function quota(u: AdminUser) {
  return [
    { key: 'vcpu', used: String(u.vcpu_used), limit: String(u.vcpu_limit), over: u.vcpu_used > u.vcpu_limit },
    { key: 'ram', used: gib(u.memory_used_mib), limit: gib(u.memory_limit_mib), over: u.memory_used_mib > u.memory_limit_mib },
    { key: 'disk', used: gib(u.disk_used_mib), limit: gib(u.disk_limit_mib), over: u.disk_used_mib > u.disk_limit_mib },
  ]
}

function fmtDate(s: string) {
  const d = new Date(s)
  if (Number.isNaN(d.getTime())) return s
  const pad = (n: number) => String(n).padStart(2, '0')
  const h = d.getHours() % 12 || 12
  return `${pad(d.getDate())}-${pad(d.getMonth() + 1)}-${d.getFullYear()} ${pad(h)}:${pad(d.getMinutes())}:${pad(d.getSeconds())} ${d.getHours() < 12 ? 'AM' : 'PM'}`
}

async function load() {
  loading.value = true
  error.value = null
  try {
    const res = await authFetch(`/admin/users?limit=${limit.value}&offset=${offset.value}`)
    if (!res.ok) throw new Error(`HTTP ${res.status}`)
    const data = await res.json()
    items.value = data.items ?? []
    total.value = data.total ?? 0
  }
  catch (e) {
    error.value = e instanceof Error ? e.message : 'Failed to load users'
  }
  finally {
    loading.value = false
  }
}
onMounted(load)

const page = computed(() => Math.floor(offset.value / limit.value) + 1)
const pageCount = computed(() => Math.max(1, Math.ceil(total.value / limit.value)))
function next() {
  if (offset.value + limit.value < total.value) {
    offset.value += limit.value
    load()
  }
}
function prev() {
  if (offset.value > 0) {
    offset.value = Math.max(0, offset.value - limit.value)
    load()
  }
}

const createOpen = ref(false)
const creating = ref(false)
const createError = ref<string | null>(null)
const form = reactive({ username: '', email: '', password: '', first_name: '', last_name: '', user_type: 'user' })

function resetForm() {
  Object.assign(form, { username: '', email: '', password: '', first_name: '', last_name: '', user_type: 'user' })
  createError.value = null
}

async function create() {
  creating.value = true
  createError.value = null
  try {
    const res = await authFetch('/admin/users', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(form),
    })
    if (!res.ok) throw new Error((await readMessage(res)) || `HTTP ${res.status}`)
    createOpen.value = false
    resetForm()
    offset.value = 0
    await load()
  }
  catch (e) {
    createError.value = e instanceof Error ? e.message : 'Could not create user'
  }
  finally {
    creating.value = false
  }
}

const toDelete = ref<AdminUser | null>(null)
const deleting = ref(false)
const deleteError = ref<string | null>(null)

async function confirmDelete() {
  if (!toDelete.value) return
  deleting.value = true
  deleteError.value = null
  try {
    const res = await authFetch(`/admin/users/${toDelete.value.id}`, { method: 'DELETE' })
    if (!res.ok) throw new Error((await readMessage(res)) || `HTTP ${res.status}`)
    toDelete.value = null
    await load()
  }
  catch (e) {
    deleteError.value = e instanceof Error ? e.message : 'Could not delete user'
  }
  finally {
    deleting.value = false
  }
}
</script>

<template>
  <AdminShell>

    <div class="mt-8 flex items-end justify-between gap-4">
      <div>
        <p class="eyebrow mb-2 text-primary-text">// admin · users</p>
        <h1 class="text-2xl font-semibold tracking-tight sm:text-3xl">Users</h1>
      </div>
      <Dialog v-model:open="createOpen" @update:open="(v: boolean) => !v && resetForm()">
        <Button class="font-mono text-xs" @click="createOpen = true">
          <Plus class="size-4" aria-hidden="true" />
          New user
        </Button>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>Create user</DialogTitle>
            <DialogDescription>Add a new account to the control plane.</DialogDescription>
          </DialogHeader>
          <form class="space-y-4" :aria-busy="creating" @submit.prevent="create">
            <div class="grid grid-cols-1 gap-3 min-[380px]:grid-cols-2">
              <div class="space-y-2">
                <Label for="c-first">First name</Label>
                <Input id="c-first" v-model="form.first_name" />
              </div>
              <div class="space-y-2">
                <Label for="c-last">Last name</Label>
                <Input id="c-last" v-model="form.last_name" />
              </div>
            </div>
            <div class="space-y-2">
              <Label for="c-username">Username</Label>
              <Input id="c-username" v-model="form.username" autocomplete="off" required />
            </div>
            <div class="space-y-2">
              <Label for="c-email">Email</Label>
              <Input id="c-email" v-model="form.email" type="email" autocomplete="off" required />
            </div>
            <div class="space-y-2">
              <Label for="c-password">Password</Label>
              <Input id="c-password" v-model="form.password" type="password" autocomplete="new-password" required />
            </div>
            <div class="space-y-2">
              <Label for="c-role">Role</Label>
              <div class="*:w-full">
                <NativeSelect id="c-role" v-model="form.user_type">
                  <NativeSelectOption value="user">user</NativeSelectOption>
                  <NativeSelectOption value="admin">admin</NativeSelectOption>
                </NativeSelect>
              </div>
            </div>

            <FormError id="create-user-error" :message="createError" />

            <DialogFooter>
              <DialogClose as-child>
                <Button type="button" variant="outline" class="font-mono text-xs">Cancel</Button>
              </DialogClose>
              <Button type="submit" class="font-mono text-xs" :disabled="creating">
                {{ creating ? 'Creating…' : 'Create' }}
              </Button>
            </DialogFooter>
          </form>
        </DialogContent>
      </Dialog>
    </div>

    <Alert v-if="error" variant="destructive" class="mt-6">
      <AlertTitle>Could not load users</AlertTitle>
      <AlertDescription>{{ error }}</AlertDescription>
    </Alert>

    <DataTable
      label="Users"
      :columns="columns"
      :loading="loading"
      loading-label="Loading users…"
      :empty="!items.length"
      class="mt-6"
    >
      <template #empty>
        No users found.
      </template>
      <TableRow v-for="u in items" :key="u.id">
        <TableCell>
          <NuxtLink
            :to="`/admin/model/users/${u.id}`"
            class="font-mono text-primary-text underline decoration-primary-text/40 underline-offset-4 transition-colors hover:decoration-primary-text focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
            :aria-label="`View details for ${u.username}`"
          >
            {{ u.username }}
          </NuxtLink>
        </TableCell>
        <TableCell class="text-muted-foreground">{{ u.email }}</TableCell>
        <TableCell>{{ [u.first_name, u.last_name].filter(Boolean).join(' ') || '—' }}</TableCell>
        <TableCell>
          <Badge :variant="u.user_type === 'admin' ? 'default' : 'secondary'" class="font-mono">
            {{ u.user_type }}
          </Badge>
        </TableCell>
        <TableCell v-for="q in quota(u)" :key="q.key" class="font-mono text-xs font-semibold">
          <span :class="q.over && 'text-destructive'">{{ q.used }}</span><span class="font-normal text-muted-foreground">/</span>{{ q.limit }}
        </TableCell>
        <TableCell class="text-muted-foreground">{{ fmtDate(u.created_at) }}</TableCell>
        <TableCell :class="['text-right', stickyCell]">
          <Button
            variant="ghost"
            size="icon"
            class="text-destructive hover:text-destructive"
            :disabled="u.id === currentUser?.id"
            :aria-label="u.id === currentUser?.id
              ? `Cannot delete ${u.username}: this is your own account`
              : `Delete user ${u.username}`"
            @click="toDelete = u"
          >
            <Trash2 class="size-4" aria-hidden="true" />
          </Button>
        </TableCell>
      </TableRow>
    </DataTable>

    <nav aria-label="Users pagination" class="mt-4 flex flex-wrap items-center justify-between gap-3 font-mono text-xs text-muted-foreground">
      <span>{{ total }} total · page {{ page }} / {{ pageCount }}</span>
      <div class="flex gap-2">
        <Button variant="outline" size="sm" class="font-mono text-xs" :disabled="offset <= 0 || loading" aria-label="Previous page of users" @click="prev">Prev</Button>
        <Button variant="outline" size="sm" class="font-mono text-xs" :disabled="offset + limit >= total || loading" aria-label="Next page of users" @click="next">Next</Button>
      </div>
    </nav>

    <Dialog :open="!!toDelete" @update:open="(v: boolean) => { if (!v) toDelete = null }">
      <DialogContent>
        <DialogHeader>
          <DialogTitle>Delete user</DialogTitle>
          <DialogDescription>
            This permanently removes <span class="font-mono text-foreground">{{ toDelete?.username }}</span>
            and all of their sessions. This cannot be undone.
          </DialogDescription>
        </DialogHeader>
        <FormError id="delete-user-error" :message="deleteError" />
        <DialogFooter>
          <DialogClose as-child>
            <Button type="button" variant="outline" class="font-mono text-xs">Cancel</Button>
          </DialogClose>
          <Button variant="destructive" class="font-mono text-xs" :disabled="deleting" @click="confirmDelete">
            {{ deleting ? 'Deleting…' : 'Delete' }}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  </AdminShell>
</template>
