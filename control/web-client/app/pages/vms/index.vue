<script setup lang="ts">
import { Check, ChevronsUpDown, Copy, Plus, RefreshCw, Trash2, X } from '@lucide/vue'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import {
  Command,
  CommandEmpty,
  CommandGroup,
  CommandInput,
  CommandItem,
  CommandList,
} from '@/components/ui/command'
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
import { Popover, PopoverContent, PopoverTrigger } from '@/components/ui/popover'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { Skeleton } from '@/components/ui/skeleton'
import { Switch } from '@/components/ui/switch'
import { TableCell, TableRow } from '@/components/ui/table'
import { Tabs, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { Textarea } from '@/components/ui/textarea'
import type { DataTableColumn } from '@/lib/table'
import type { DestinationGroup, TargetForm } from '@/lib/targets'
import { blankTarget, toTargetPayload } from '@/lib/targets'
import { recipeSummary, recipeTargetToForm, type Recipe, type RecipeIntegration } from '@/lib/recipes'
import GroupPicker from '@/components/GroupPicker.vue'
import TargetFormRow from '@/components/TargetFormRow.vue'

const maxTargets = 32

const columns: DataTableColumn[] = [
  { key: 'name', label: 'Name' },
  { key: 'status', label: 'Status' },
  { key: 'size', label: 'Size' },
  { key: 'disk', label: 'Disk' },
  { key: 'address', label: 'Address' },
  { key: 'created', label: 'Created' },
  { key: 'power', label: 'Power' },
  { key: 'actions', label: 'Actions', align: 'right' },
]

definePageMeta({ middleware: ['auth'] })
useHead({ title: 'vms' })

interface VM {
  id: string
  client_id: string
  vm_id: string
  name: string
  default_port: number
  public_ports: number[]
  status: 'pending' | 'running' | 'stopped' | 'failed' | 'gone'
  boot: string
  cpus: number
  memory_mib: number
  disk_mib: number
  disk_backend: DiskBackend
  ip: string
  last_error: string
  created_at: string
  spec: Record<string, unknown>
  expires_at: string
  shared: boolean
  created_by_username: string
}

interface Quota {
  vcpu_limit: number
  memory_limit_mib: number
  disk_limit_mib: number
  vcpu_used: number
  memory_used_mib: number
  disk_used_mib: number
}

const { authFetch } = useAuth()

const items = ref<VM[]>([])
const quota = ref<Quota | null>(null)
const hasPublicKey = ref(true)
const loading = ref(true)
const error = ref<string | null>(null)

type BadgeVariant = 'default' | 'secondary' | 'outline' | 'destructive'
const statusVariant: Record<VM['status'], BadgeVariant> = {
  running: 'default',
  pending: 'secondary',
  stopped: 'secondary',
  gone: 'outline',
  failed: 'destructive',
}

async function readMessage(res: Response): Promise<string | null> {
  try {
    const b = await res.json()
    return typeof b?.message === 'string' ? b.message : null
  }
  catch {
    return null
  }
}

function fmtMiB(mib: number) {
  if (mib < 1024) return `${mib} MiB`
  const gib = mib / 1024
  return Number.isInteger(gib) ? `${gib} GiB` : `${gib.toFixed(1)} GiB`
}

function fmtBytes(n: number) {
  if (!n) return '—'
  const units = ['B', 'KiB', 'MiB', 'GiB', 'TiB']
  let i = 0
  let v = n
  while (v >= 1024 && i < units.length - 1) {
    v /= 1024
    i++
  }
  return `${v.toFixed(v < 10 && i > 0 ? 1 : 0)} ${units[i]}`
}

function ordinal(n: number) {
  if (n % 100 >= 11 && n % 100 <= 13) return `${n}th`
  return `${n}${['th', 'st', 'nd', 'rd'][n % 10] ?? 'th'}`
}

function fmtDate(s: string) {
  if (!s) return '—'
  const d = new Date(s)
  if (Number.isNaN(d.getTime())) return s
  const date = `${ordinal(d.getDate())} ${d.toLocaleString(undefined, { month: 'long' })} ${d.getFullYear()}`
  return `${date}, ${d.toLocaleTimeString(undefined, { hour: 'numeric', minute: '2-digit' })}`
}

const nowMs = ref(Date.now())
let ttlClock: ReturnType<typeof setInterval> | null = null
onMounted(() => {
  ttlClock = setInterval(() => { nowMs.value = Date.now() }, 30_000)
})
onBeforeUnmount(() => {
  if (ttlClock) clearInterval(ttlClock)
})

function expiryLabel(s: string) {
  if (!s) return ''
  const at = new Date(s).getTime()
  if (Number.isNaN(at)) return ''
  const left = at - nowMs.value
  if (left <= 0) return 'due to be destroyed'
  const mins = Math.round(left / 60_000)
  if (mins < 60) return `destroyed in ${Math.max(1, mins)}m`
  const hours = Math.round(mins / 60)
  return hours < 24 ? `destroyed in ${hours}h` : `destroyed in ${Math.round(hours / 24)}d`
}

async function load(quiet = false) {
  if (!quiet) loading.value = true
  error.value = null
  try {
    const [vmRes, qRes, meRes] = await Promise.all([
      authFetch('/vms?limit=100'),
      authFetch('/vms/quota'),
      quiet ? null : authFetch('/me'),
    ])
    if (!vmRes.ok) throw new Error(`HTTP ${vmRes.status}`)
    if (!qRes.ok) throw new Error(`HTTP ${qRes.status}`)
    items.value = (await vmRes.json()).items ?? []
    quota.value = await qRes.json()
    if (meRes?.ok) hasPublicKey.value = !!(await meRes.json()).public_key
  }
  catch (e) {
    error.value = e instanceof Error ? e.message : 'Failed to load your VMs'
  }
  finally {
    loading.value = false
  }
}
onMounted(() => load())

const anyPending = computed(() => items.value.some(v => v.status === 'pending'))

const settleTimeoutMs = 60_000
const settling = ref<Record<string, { want: VM['status'], until: number }>>({})

const anySettling = computed(() => Object.keys(settling.value).length > 0)
const deleting = ref<string[]>([])
const anyDeleting = computed(() => deleting.value.length > 0)
let timer: ReturnType<typeof setInterval> | null = null

watch(items, (rows) => {
  const now = Date.now()
  const next: typeof settling.value = {}
  for (const [id, s] of Object.entries(settling.value)) {
    const row = rows.find(r => r.id === id)
    if (row && row.status !== s.want && now < s.until) next[id] = s
  }
  settling.value = next
  deleting.value = deleting.value.filter((id) => {
    const row = rows.find(r => r.id === id)
    return !!row && !row.last_error
  })
})

watch([anyPending, anySettling, anyDeleting], ([pending, waiting, purging]) => {
  if ((pending || waiting || purging) && !timer) {
    timer = setInterval(() => load(true), 5000)
  }
  else if (!pending && !waiting && !purging && timer) {
    clearInterval(timer)
    timer = null
  }
}, { immediate: true })

onBeforeUnmount(() => {
  if (timer) clearInterval(timer)
})

const cpuRemaining = computed(() => {
  const q = quota.value
  return q ? Math.max(0, q.vcpu_limit - q.vcpu_used) : 0
})
const memRemaining = computed(() => {
  const q = quota.value
  return q ? Math.max(0, q.memory_limit_mib - q.memory_used_mib) : 0
})
const diskRemaining = computed(() => {
  const q = quota.value
  return q ? Math.max(0, q.disk_limit_mib - q.disk_used_mib) : 0
})
const atCapacity = computed(() =>
  cpuRemaining.value < 1 || memRemaining.value < 64 || diskRemaining.value < 1)

const blockedReason = computed(() => {
  if (atCapacity.value) return 'Cannot create a VM: your allowance is fully used'
  return null
})

interface Host {
  id: string
  hostname: string
}

const hosts = ref<Host[]>([])
const hostsError = ref<string | null>(null)

async function loadHosts() {
  hostsError.value = null
  try {
    const res = await authFetch('/vms/hosts')
    if (!res.ok) throw new Error(`HTTP ${res.status}`)
    hosts.value = (await res.json()).items ?? []
  }
  catch (e) {
    hostsError.value = e instanceof Error ? e.message : 'Could not load hosts'
  }
}

function hostLabel(h: Host) {
  return h.hostname || `${h.id.slice(0, 8)}…`
}

interface Kernel {
  id: string
  name: string
  description: string
  size_bytes: number
  created_at: string
  // OS images only: the port the container image exposes, and where the rootfs
  // came from.
  default_port?: number
  source?: string
  oci_ref?: string
  file_name?: string
}

function imageSource(o: Kernel) {
  return o.source === 'oci' ? o.oci_ref : o.file_name
}

const kernels = ref<Kernel[]>([])
const kernelsError = ref<string | null>(null)
const kernelOpen = ref(false)

const osImages = ref<Kernel[]>([])
const osImagesError = ref<string | null>(null)
const osImageOpen = ref(false)

async function loadKernels() {
  kernelsError.value = null
  try {
    const res = await authFetch('/vms/kernels')
    if (!res.ok) throw new Error(`HTTP ${res.status}`)
    kernels.value = (await res.json()).items ?? []
  }
  catch (e) {
    kernelsError.value = e instanceof Error ? e.message : 'Could not load kernels'
  }
}

const dockerImagesEnabled = ref(false)

type DiskBackend = 'local' | 'fsx'
const diskBackendLabels: Record<DiskBackend, string> = { local: 'Host disk', fsx: 'FSx for OpenZFS' }
const diskBackends = ref<DiskBackend[]>([])
const diskBackendChoices = computed(() => diskBackends.value.length ? diskBackends.value : [form.disk_backend])

async function loadFeatures() {
  const res = await authFetch('/vms/features').catch(() => null)
  if (!res?.ok) return
  const f = await res.json()
  dockerImagesEnabled.value = !!f.docker_images
  diskBackends.value = f.disk_backends ?? []
  if (!diskBackends.value.includes(form.disk_backend)) form.disk_backend = diskBackends.value[0] ?? 'local'
}

async function loadOSImages() {
  osImagesError.value = null
  try {
    const res = await authFetch('/vms/osimages')
    if (!res.ok) throw new Error(`HTTP ${res.status}`)
    osImages.value = (await res.json()).items ?? []
  }
  catch (e) {
    osImagesError.value = e instanceof Error ? e.message : 'Could not load OS images'
  }
}

const createOpen = ref(false)
const creating = ref(false)
const createError = ref<string | null>(null)

const blankForm = {
  client_id: '',
  name: '',
  cpus: '1',
  memory_gb: '0.5',
  default_port: '8000',
  public_ports: '',
  disk_gb: '5',
  disk_backend: 'local' as DiskBackend,
  kernel_id: '',
  osimage_id: '',
  ttl_seconds: '0',
  init_script: '',
}
const form = reactive({ ...blankForm })
const maxInitScriptBytes = 64 * 1024

const targets = ref<TargetForm[]>([])
const groups = ref<DestinationGroup[]>([])
const pickedGroups = ref<string[]>([])
const groupTTLs = ref<Record<string, number>>({})

async function loadGroups() {
  const res = await authFetch('/destination-groups').catch(() => null)
  if (res?.ok) groups.value = (await res.json()).items ?? []
}

function addTargetRow() {
  targets.value = [...targets.value, blankTarget()]
}

function removeTargetRow(i: number) {
  targets.value = targets.value.filter((_, n) => n !== i)
}

const selectedKernel = computed(() => kernels.value.find(k => k.id === form.kernel_id) ?? null)
const selectedOSImage = computed(() => osImages.value.find(o => o.id === form.osimage_id) ?? null)
// A disk image boots its own kernel and runs its own init.
const diskImage = computed(() => selectedOSImage.value?.source === 'disk')

function pickKernel(id: string) {
  form.kernel_id = id
  kernelOpen.value = false
}

function pickOSImage(id: string) {
  form.osimage_id = id
  osImageOpen.value = false
  const port = osImages.value.find(o => o.id === id)?.default_port
  if (port) form.default_port = String(port)
}

interface OwnedOSImage {
  id: string
  name: string
  status: string
  status_detail: string
}

const addImageOpen = ref(false)
const addImage = reactive({ name: '', ociRef: '' })
const addingImage = ref(false)
const addImageError = ref<string | null>(null)
const buildingImage = ref<OwnedOSImage | null>(null)
let buildPoll: ReturnType<typeof setInterval> | null = null

function stopBuildPoll() {
  if (buildPoll) {
    clearInterval(buildPoll)
    buildPoll = null
  }
}
onBeforeUnmount(stopBuildPoll)

function openAddImage() {
  osImageOpen.value = false
  addImageError.value = null
  addImageOpen.value = true
}

function cancelAddImage() {
  addImageOpen.value = false
  addImage.name = ''
  addImage.ociRef = ''
  addImageError.value = null
}

const canAddImage = computed(() => !!addImage.name.trim() && !!addImage.ociRef.trim())

async function queueImage() {
  if (!canAddImage.value) return
  addingImage.value = true
  addImageError.value = null
  try {
    const res = await authFetch('/vms/osimages', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ name: addImage.name.trim(), oci_ref: addImage.ociRef.trim() }),
    })
    const body = await res.json().catch(() => null)
    if (!res.ok) throw new Error(typeof body?.message === 'string' ? body.message : `HTTP ${res.status}`)
    buildingImage.value = body as OwnedOSImage
    cancelAddImage()
    stopBuildPoll()
    buildPoll = setInterval(pollBuild, 5000)
  }
  catch (e) {
    addImageError.value = e instanceof Error ? e.message : 'Could not add the Docker image'
  }
  finally {
    addingImage.value = false
  }
}

// The build runs on the server and takes minutes, so the dialog watches for it
// and selects the image the moment it is usable.
async function pollBuild() {
  const want = buildingImage.value
  if (!want) return stopBuildPoll()
  try {
    const res = await authFetch('/vms/osimages/mine')
    if (!res.ok) return
    const rows: OwnedOSImage[] = (await res.json()).items ?? []
    const row = rows.find(o => o.id === want.id)
    if (!row) return stopBuildPoll()
    buildingImage.value = row
    if (row.status === 'ready') {
      stopBuildPoll()
      await loadOSImages()
      pickOSImage(row.id)
    }
    else if (row.status === 'failed') {
      stopBuildPoll()
    }
  }
  catch {
    // A blip is not worth surfacing; the next tick tries again.
  }
}

function resetForm() {
  Object.assign(form, blankForm)
  targets.value = []
  pickedGroups.value = []
  groupTTLs.value = {}
  fromRecipe.value = null
  recipeIntegrations.value = []
  recipeWarnings.value = []
  createTab.value = 'configure'
  createError.value = null
  copiedFrom.value = null
  cancelAddImage()
  buildingImage.value = null
  stopBuildPoll()
}

const copiedFrom = ref<string | null>(null)
const fromRecipe = ref<string | null>(null)
const recipeIntegrations = ref<(RecipeIntegration & { name: string })[]>([])
const recipeWarnings = ref<string[]>([])
const route = useRoute()
const integrationsApi = useIntegrations()

const createTab = ref<'configure' | 'recipes'>('configure')
const recipes = ref<Recipe[] | null>(null)
const recipesError = ref<string | null>(null)

async function loadRecipes() {
  recipesError.value = null
  try {
    const res = await authFetch('/recipes')
    if (!res.ok) throw new Error((await readMessage(res)) || `HTTP ${res.status}`)
    recipes.value = (await res.json()).items ?? []
  }
  catch (e) {
    recipesError.value = e instanceof Error ? e.message : 'Could not load your recipes'
  }
}

watch(createTab, (tab) => {
  if (tab === 'recipes') void loadRecipes()
})

async function openRecipe(id: string) {
  resetForm()
  createOpen.value = true
  try {
    const res = await authFetch(`/recipes/${id}`)
    if (!res.ok) throw new Error((await readMessage(res)) || `HTTP ${res.status}`)
    await applyRecipe(await res.json())
  }
  catch (e) {
    createError.value = e instanceof Error ? e.message : 'Could not load the recipe'
  }
}

// Anything the recipe leaves out keeps the form's own default.
async function applyRecipe(r: Recipe) {
  const kept = { client_id: form.client_id, name: form.name }
  resetForm()
  Object.assign(form, kept)
  fromRecipe.value = r.name
  const c = r.config
  if (c.cpus) form.cpus = String(c.cpus)
  if (c.memory_mib) form.memory_gb = miBToGB(c.memory_mib)
  if (c.disk_size) form.disk_gb = miBToGB(sizeStrToMiB(c.disk_size) ?? 0) || form.disk_gb
  if (c.default_port) form.default_port = String(c.default_port)
  if (c.public_ports?.length) form.public_ports = c.public_ports.join(', ')
  if (c.ttl_seconds) form.ttl_seconds = String(c.ttl_seconds)
  if (c.init_script) form.init_script = c.init_script
  targets.value = (c.targets ?? []).map(recipeTargetToForm)

  const [owned] = await Promise.all([
    c.integrations?.length ? integrationsApi.list().catch(() => null) : [],
    loadHosts(), loadKernels(), loadOSImages(), loadFeatures(), loadGroups(),
  ])
  for (const rg of c.groups ?? []) {
    if (!groups.value.some(g => g.id === rg.group_id)) {
      recipeWarnings.value.push('A destination group in the recipe no longer exists and is left out.')
      continue
    }
    pickedGroups.value.push(rg.group_id)
    if (rg.ttl_seconds) groupTTLs.value[rg.group_id] = rg.ttl_seconds
  }
  if (!form.client_id && hosts.value.length === 1) form.client_id = hosts.value[0]!.id
  form.kernel_id = kernels.value.some(k => k.id === c.kernel_id) ? c.kernel_id! : kernels.value[0]?.id ?? ''
  if (c.kernel_id && form.kernel_id !== c.kernel_id) recipeWarnings.value.push('The recipe\'s kernel is gone, so the newest one is picked.')
  if (c.osimage_id) {
    if (osImages.value.some(o => o.id === c.osimage_id)) form.osimage_id = c.osimage_id
    else recipeWarnings.value.push('The recipe\'s OS image is no longer available; pick another.')
  }
  for (const ri of c.integrations ?? []) {
    const found = owned?.find(i => i.id === ri.id)
    if (found) recipeIntegrations.value.push({ ...ri, name: found.name })
    else if (owned) recipeWarnings.value.push('An integration in the recipe no longer exists and is left out.')
    else recipeIntegrations.value.push({ ...ri, name: ri.id })
  }
}

onMounted(() => {
  const id = route.query.recipe
  if (typeof id !== 'string' || !id) return
  void navigateTo({ query: {} }, { replace: true })
  void openRecipe(id)
})

async function openCreate() {
  resetForm()
  copiedFrom.value = null
  createOpen.value = true
  await Promise.all([loadHosts(), loadKernels(), loadOSImages(), loadFeatures(), loadGroups()])
  if (hosts.value.length === 1) form.client_id = hosts.value[0]!.id
  form.kernel_id = kernels.value[0]?.id ?? ''
}

function copyable(v: VM) {
  return !!(v.spec?.kernel || v.spec?.rootfs_tar || v.spec?.rootfs)
}

function specStr(spec: Record<string, unknown>, key: string) {
  const v = spec?.[key]
  return typeof v === 'string' ? v : ''
}

async function openCopy(v: VM) {
  resetForm()
  copiedFrom.value = v.name || v.vm_id || 'that VM'

  form.cpus = String(v.cpus || 1)
  form.memory_gb = miBToGB(v.memory_mib || 512)
  form.default_port = String(v.default_port || 8000)
  form.public_ports = (v.public_ports ?? []).join(', ')
  form.disk_gb = miBToGB(sizeStrToMiB(specStr(v.spec, 'disk_size')) ?? 0) || blankForm.disk_gb
  form.disk_backend = v.disk_backend || 'local'
  form.init_script = specStr(v.spec, 'init_script')

  createOpen.value = true
  await Promise.all([loadHosts(), loadKernels(), loadOSImages(), loadFeatures(), loadGroups()])
  form.kernel_id = kernels.value[0]?.id ?? ''
  if (hosts.value.some(h => h.id === v.client_id)) form.client_id = v.client_id
  else if (hosts.value.length === 1) form.client_id = hosts.value[0]!.id
}

const wouldExceed = computed(() => {
  const q = quota.value
  if (!q) return false
  const cpus = Number(form.cpus)
  const mem = gbToMiB(form.memory_gb)
  const disk = String(form.disk_gb).trim() ? gbToMiB(form.disk_gb) : 0
  if (!Number.isFinite(cpus) || mem === null || disk === null) return false
  return q.vcpu_used + cpus > q.vcpu_limit
    || q.memory_used_mib + mem > q.memory_limit_mib
    || q.disk_used_mib + disk > q.disk_limit_mib
})

const namePattern = /^[a-z0-9]+(-[a-z0-9]+)*$/

function parsePorts(s: string): number[] {
  return s.split(',').map(p => p.trim()).filter(Boolean).map(Number)
}

function validate(): string | null {
  const name = form.name.trim()
  if (name && (name.length < 3 || name.length > 52)) {
    return 'A name must be between 3 and 52 characters.'
  }
  if (name && !namePattern.test(name)) {
    return 'A name must be lowercase letters, digits and single hyphens — e.g. hello-kitty.'
  }
  const defaultPort = Number(form.default_port)
  if (!Number.isInteger(defaultPort) || defaultPort < 1 || defaultPort > 65535) {
    return 'The default port must be a whole number between 1 and 65535.'
  }
  if (parsePorts(form.public_ports).some(p => !Number.isInteger(p) || p < 1 || p > 65535)) {
    return 'Public ports must be whole numbers between 1 and 65535, separated by commas.'
  }
  const cpus = Number(form.cpus)
  const memory = gbToMiB(form.memory_gb)
  if (!Number.isInteger(cpus) || cpus < 1) return 'vCPU must be a whole number of at least 1.'
  if (memory === null || memory < 64) return 'Memory must be a number of GB, at least 0.0625 (64 MiB).'
  if (!diskImage.value && !form.kernel_id) return 'Choose a kernel.'
  if (!form.osimage_id) return 'Choose an OS image.'
  if (diskImage.value && form.init_script.trim()) return 'A disk image runs its own init, so it cannot take an init script.'
  if (diskImage.value && form.disk_backend === 'fsx') return 'A disk image can only use the host disk.'
  if (String(form.disk_gb).trim() && !gbToMiB(form.disk_gb)) {
    return 'Disk size must be a number of GB greater than 0 — e.g. 5.'
  }
  const ttl = Number(form.ttl_seconds)
  if (!Number.isInteger(ttl) || ttl < 0) return 'TTL must be a whole number of seconds, or 0 for no limit.'
  if (ttl > 0 && ttl < 10) return 'A TTL must be at least 10 seconds. Use 0 for no limit.'
  if (ttl > 30 * 24 * 3600) return 'A TTL must be at most 30 days (2592000 seconds).'
  if (new TextEncoder().encode(form.init_script).length > maxInitScriptBytes) return 'The init script must be at most 64 KiB.'

  if (targets.value.length > maxTargets) {
    return `A VM can start with at most ${maxTargets} destinations. Add the rest after it is created.`
  }
  for (const [i, t] of targets.value.entries()) {
    if (!t.destination.trim()) return `Destination ${i + 1} is empty. Fill it in or remove the row.`
    const tttl = Number(t.ttl_seconds)
    if (!Number.isInteger(tttl) || tttl < 0) return `Destination ${i + 1}: TTL must be a whole number of seconds, or 0.`
    if (tttl > 0 && tttl < 10) return `Destination ${i + 1}: a TTL must be at least 10 seconds. Use 0 for permanent.`
    if (tttl > 30 * 24 * 3600) return `Destination ${i + 1}: a TTL must be at most 30 days (2592000 seconds).`
  }
  return null
}

async function create() {
  const problem = validate()
  if (problem) {
    createError.value = problem
    return
  }
  creating.value = true
  createError.value = null
  try {
    const res = await authFetch('/vms', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({
        client_id: form.client_id,
        name: form.name,
        cpus: Number(form.cpus),
        memory_mib: gbToMiB(form.memory_gb),
        default_port: Number(form.default_port),
        public_ports: parsePorts(form.public_ports),
        disk_size: gbToSizeStr(form.disk_gb),
        disk_backend: form.disk_backend,
        kernel_id: diskImage.value ? '' : form.kernel_id,
        osimage_id: form.osimage_id,
        ttl_seconds: Number(form.ttl_seconds),
        targets: targets.value.map(toTargetPayload),
        groups: pickedGroups.value.map(id => ({ group_id: id, ttl_seconds: groupTTLs.value[id] ?? 0 })),
        init_script: form.init_script,
        integrations: recipeIntegrations.value.map(({ id, repos }) => ({ id, repos })),
      }),
    })
    if (!res.ok) throw new Error((await readMessage(res)) || `HTTP ${res.status}`)
    const created = await res.json()
    createOpen.value = false
    resetForm()
    if (created?.id) await navigateTo(`/vms/${created.id}`)
    else await load(true)
  }
  catch (e) {
    createError.value = e instanceof Error ? e.message : 'Could not create the VM'
  }
  finally {
    creating.value = false
  }
}

function isRunning(v: VM) {
  const want = settling.value[v.id]?.want
  return want ? want === 'running' : v.status === 'running'
}

function switchable(v: VM) {
  return !!v.vm_id && !!v.client_id && (v.status === 'running' || v.status === 'stopped')
}

async function toggleRunning(v: VM, run: boolean) {
  actionError.value = null
  settling.value = {
    ...settling.value,
    [v.id]: { want: run ? 'running' : 'stopped', until: Date.now() + settleTimeoutMs },
  }
  try {
    const res = await authFetch(`/vms/${v.id}/${run ? 'start' : 'stop'}`, { method: 'POST' })
    if (!res.ok) throw new Error((await readMessage(res)) || `HTTP ${res.status}`)
    await load(true)
  }
  catch (e) {
    const next = { ...settling.value }
    delete next[v.id]
    settling.value = next
    actionError.value = e instanceof Error ? e.message : `Could not ${run ? 'start' : 'stop'} the VM`
  }
}

const toDelete = ref<VM | null>(null)
const working = ref(false)
const actionError = ref<string | null>(null)

function deletable(v: VM) {
  return v.status !== 'pending'
}

async function confirmDelete() {
  if (!toDelete.value) return
  const id = toDelete.value.id
  working.value = true
  actionError.value = null
  try {
    const res = await authFetch(`/vms/${id}`, { method: 'DELETE' })
    if (!res.ok) throw new Error((await readMessage(res)) || `HTTP ${res.status}`)
    if (res.status === 202) deleting.value = [...deleting.value, id]
    toDelete.value = null
    await load(true)
  }
  catch (e) {
    actionError.value = e instanceof Error ? e.message : 'Could not delete the VM'
  }
  finally {
    working.value = false
  }
}
</script>

<template>
  <div class="mx-auto max-w-6xl px-4 py-12 sm:px-6">
    <div class="flex flex-wrap items-end justify-between gap-4">
      <div>
        <p class="eyebrow mb-2 text-primary-text">// vms</p>
        <h1 class="text-2xl font-semibold tracking-tight sm:text-3xl">Your VMs</h1>
      </div>
      <div class="flex items-center gap-2">
        <Button variant="outline" size="sm" class="font-mono text-xs" :disabled="loading" aria-label="Refresh your VMs" @click="load()">
          <RefreshCw class="size-4" aria-hidden="true" />
          Refresh
        </Button>
        <Dialog v-model:open="createOpen" @update:open="(v: boolean) => !v && resetForm()">
          <Button
            class="font-mono text-xs"
            :disabled="!!blockedReason"
            :aria-label="blockedReason ?? 'Create a VM'"
            @click="openCreate"
          >
            <Plus class="size-4" aria-hidden="true" />
            New VM
          </Button>
          <DialogContent class="max-h-[85svh] overflow-y-auto sm:max-w-3xl">
            <DialogHeader>
              <DialogTitle>{{ fromRecipe ? `New VM from ${fromRecipe}` : copiedFrom ? 'New VM from a copy' : 'New VM' }}</DialogTitle>
              <DialogDescription>
                <template v-if="fromRecipe">
                  Prefilled from the recipe <span class="font-mono">{{ fromRecipe }}</span>; anything it
                  leaves out keeps its default. Change whatever you need.
                </template>
                <template v-else-if="copiedFrom">
                  Prefilled from <span class="font-mono">{{ copiedFrom }}</span>. Nothing is created
                  until you submit, so change whatever you need first.
                </template>
                <template v-else>
                  Pushed to the host you pick, or a random one, which downloads the images and boots it. Building takes
                  a few minutes — the row stays <span class="font-mono">pending</span> until it reports back.
                </template>
              </DialogDescription>
            </DialogHeader>

            <Tabs v-model="createTab">
              <TabsList class="h-8">
                <TabsTrigger value="configure" class="h-7 font-mono text-xs">configure</TabsTrigger>
                <TabsTrigger value="recipes" class="h-7 font-mono text-xs">recipes</TabsTrigger>
              </TabsList>
            </Tabs>

            <div v-if="createTab === 'recipes'" class="space-y-2" aria-live="polite">
              <p v-if="recipesError" class="text-sm text-destructive">{{ recipesError }}</p>
              <div v-else-if="recipes === null" class="space-y-2" aria-hidden="true">
                <Skeleton v-for="n in 2" :key="n" class="h-14 w-full" />
              </div>
              <div v-else-if="!recipes.length" class="rounded-lg border border-dashed border-border p-6 text-center text-sm text-muted-foreground">
                No recipes yet. Save one under
                <NuxtLink to="/recipes" class="font-mono underline underline-offset-4">Recipes</NuxtLink>,
                or from an existing VM's page.
              </div>
              <ul v-else class="divide-y divide-border rounded-lg border border-border">
                <li v-for="r in recipes" :key="r.id">
                  <button
                    type="button"
                    class="flex w-full flex-wrap items-start gap-3 p-3 text-left transition-colors hover:bg-muted/50 focus-visible:outline-2 focus-visible:outline-ring"
                    @click="applyRecipe(r)"
                  >
                    <span class="min-w-0 flex-1">
                      <span class="block truncate font-mono text-sm font-medium">{{ r.name }}</span>
                      <span v-if="r.description" class="mt-0.5 block text-xs text-muted-foreground">{{ r.description }}</span>
                      <span class="mt-1.5 flex flex-wrap gap-1.5">
                        <Badge v-for="x in recipeSummary(r.config)" :key="x" variant="secondary" class="font-mono text-xs font-normal">{{ x }}</Badge>
                        <span v-if="!recipeSummary(r.config).length" class="font-mono text-xs text-muted-foreground">all defaults</span>
                      </span>
                    </span>
                    <span class="shrink-0 font-mono text-xs text-primary-text">Use →</span>
                  </button>
                </li>
              </ul>
            </div>

            <form v-show="createTab === 'configure'" class="space-y-4" :aria-busy="creating" @submit.prevent="create">
              <ul v-if="recipeWarnings.length" class="space-y-1 rounded-md border border-border bg-muted/40 p-3 text-xs text-muted-foreground" role="status">
                <li v-for="w in recipeWarnings" :key="w">{{ w }}</li>
              </ul>
              <div class="space-y-2">
                <Label for="vm-host">Host</Label>
                <Select v-model="form.client_id">
                  <SelectTrigger id="vm-host" class="w-full">
                    <SelectValue placeholder="Any connected host" />
                  </SelectTrigger>
                  <SelectContent>
                    <SelectItem v-for="h in hosts" :key="h.id" :value="h.id">
                      {{ hostLabel(h) }}
                    </SelectItem>
                  </SelectContent>
                </Select>
                <p v-if="hostsError" class="text-xs text-destructive">{{ hostsError }}</p>
                <p v-else-if="!hosts.length" class="text-xs text-muted-foreground">
                  No host is connected right now.
                </p>
              </div>

              <div class="space-y-2">
                <Label for="vm-name">Name</Label>
                <Input
                  id="vm-name"
                  v-model="form.name"
                  placeholder="leave empty for a generated name"
                  aria-describedby="vm-name-hint"
                />
                <p id="vm-name-hint" class="text-xs text-muted-foreground">
                  Lowercase letters, digits and single hyphens, 3–52 characters. Unique across every
                  VM, because requests are routed to it by this name.
                </p>
              </div>

              <div class="space-y-2">
                <Label for="vm-osimage">OS image</Label>
                <Popover v-model:open="osImageOpen">
                  <PopoverTrigger as-child>
                    <Button
                      id="vm-osimage"
                      type="button"
                      variant="outline"
                      role="combobox"
                      :aria-expanded="osImageOpen"
                      class="w-full justify-between font-mono text-xs font-normal"
                      :disabled="!osImages.length"
                    >
                      <span class="truncate">
                        {{ selectedOSImage?.name ?? (osImages.length ? 'Choose an OS image' : 'No OS images available') }}
                      </span>
                      <ChevronsUpDown class="size-4 shrink-0 opacity-50" aria-hidden="true" />
                    </Button>
                  </PopoverTrigger>
                  <PopoverContent class="w-(--reka-popover-trigger-width) p-0">
                    <Command>
                      <CommandInput placeholder="Search by name or image…" />
                      <CommandList>
                        <CommandEmpty>No OS image matches that.</CommandEmpty>
                        <CommandGroup>
                          <CommandItem
                            v-for="o in osImages"
                            :key="o.id"
                            :value="`${o.name} ${imageSource(o) ?? ''}`"
                            class="items-start gap-2"
                            @select="pickOSImage(o.id)"
                          >
                            <Check
                              class="mt-0.5 size-4 shrink-0"
                              :class="o.id === form.osimage_id ? 'opacity-100' : 'opacity-0'"
                              aria-hidden="true"
                            />
                            <span class="min-w-0 flex-1">
                              <span class="block truncate font-mono text-xs">{{ o.name }}</span>
                              <span
                                v-if="imageSource(o)"
                                class="block truncate font-mono text-[0.7rem] text-muted-foreground"
                              >
                                {{ imageSource(o) }}
                              </span>
                            </span>
                            <span class="mt-0.5 shrink-0 font-mono text-xs text-muted-foreground">
                              {{ fmtBytes(o.size_bytes) }}
                            </span>
                          </CommandItem>
                        </CommandGroup>
                      </CommandList>
                    </Command>
                    <div v-if="dockerImagesEnabled" class="border-t border-border p-1">
                      <Button
                        type="button"
                        variant="ghost"
                        class="w-full justify-start gap-2 font-mono text-xs font-normal"
                        @click="openAddImage"
                      >
                        <Plus class="size-4 shrink-0" aria-hidden="true" />
                        Add a Docker image
                      </Button>
                    </div>
                  </PopoverContent>
                </Popover>

                <Button
                  v-if="dockerImagesEnabled && !osImages.length && !osImagesError"
                  type="button"
                  variant="outline"
                  class="w-full justify-start gap-2 font-mono text-xs font-normal"
                  @click="openAddImage"
                >
                  <Plus class="size-4 shrink-0" aria-hidden="true" />
                  Add a Docker image
                </Button>

                <div v-if="dockerImagesEnabled && addImageOpen" class="space-y-3 rounded-md border border-border bg-muted/30 p-3">
                  <div class="space-y-2">
                    <Label for="vm-img-name">Image name</Label>
                    <Input
                      id="vm-img-name"
                      v-model="addImage.name"
                      maxlength="128"
                      placeholder="marimo"
                      autocomplete="off"
                      spellcheck="false"
                    />
                  </div>
                  <div class="space-y-2">
                    <Label for="vm-img-ref">Docker image</Label>
                    <Input
                      id="vm-img-ref"
                      v-model="addImage.ociRef"
                      maxlength="512"
                      placeholder="ghcr.io/marimo-team/marimo:latest-sql"
                      autocomplete="off"
                      spellcheck="false"
                      class="font-mono text-xs"
                      aria-describedby="vm-img-ref-hint"
                    />
                    <p id="vm-img-ref-hint" class="text-xs text-muted-foreground">
                      Pulled and flattened into a root filesystem, which takes a few minutes. It has
                      to be public, and it joins the catalogue for everyone.
                    </p>
                  </div>
                  <FormError id="vm-add-image-error" :message="addImageError" />
                  <div class="flex justify-end gap-2">
                    <Button type="button" variant="outline" class="font-mono text-xs" @click="cancelAddImage">
                      Cancel
                    </Button>
                    <Button
                      type="button"
                      class="font-mono text-xs"
                      :disabled="addingImage || !canAddImage"
                      @click="queueImage"
                    >
                      {{ addingImage ? 'Queueing…' : 'Build it' }}
                    </Button>
                  </div>
                </div>

                <p
                  v-if="buildingImage && buildingImage.status !== 'ready'"
                  class="text-xs"
                  :class="buildingImage.status === 'failed' ? 'text-destructive' : 'text-muted-foreground'"
                  aria-live="polite"
                >
                  <template v-if="buildingImage.status === 'failed'">
                    {{ buildingImage.name }} could not be built{{ buildingImage.status_detail ? `: ${buildingImage.status_detail}` : '' }}
                  </template>
                  <template v-else>
                    Building {{ buildingImage.name }}… it is selected here as soon as it is ready, and
                    it keeps building if you close this dialog.
                  </template>
                </p>

                <p
                  v-if="selectedOSImage && imageSource(selectedOSImage)"
                  class="font-mono text-xs break-all text-muted-foreground"
                >
                  {{ imageSource(selectedOSImage) }}
                </p>
                <p v-if="selectedOSImage?.description" class="text-xs text-muted-foreground">
                  {{ selectedOSImage.description }}
                </p>
                <p v-else-if="osImagesError" class="text-xs text-muted-foreground">
                  {{ osImagesError }}
                </p>
                <p v-else-if="!osImages.length" class="text-xs text-muted-foreground">
                  <template v-if="dockerImagesEnabled">No OS images yet. Name a Docker image above and this server builds one from it.</template>
                  <template v-else>No OS images yet. Ask an admin to add one.</template>
                </p>
              </div>

              <div class="grid gap-4 sm:grid-cols-2">
                <div class="space-y-2">
                  <Label for="vm-default-port">Default port</Label>
                  <Input
                    id="vm-default-port"
                    v-model="form.default_port"
                    type="number"
                    min="1"
                    max="65535"
                    inputmode="numeric"
                    aria-describedby="vm-default-port-hint"
                  />
                  <p id="vm-default-port-hint" class="text-xs text-muted-foreground">
                    Where a request goes when it does not pick a port.
                  </p>
                </div>
                <div class="space-y-2">
                  <Label for="vm-public-ports">Public ports</Label>
                  <Input
                    id="vm-public-ports"
                    v-model="form.public_ports"
                    placeholder="8000, 9090"
                    inputmode="numeric"
                    aria-describedby="vm-public-ports-hint"
                  />
                  <p id="vm-public-ports-hint" class="text-xs text-muted-foreground">
                    Comma separated. Empty publishes nothing.
                  </p>
                </div>
              </div>

              <div class="grid gap-4 sm:grid-cols-2">
                <div class="space-y-2">
                  <Label for="vm-cpus">vCPU</Label>
                  <Input id="vm-cpus" v-model="form.cpus" type="number" min="1" step="1" inputmode="numeric" />
                  <p class="font-mono text-xs text-muted-foreground">{{ cpuRemaining }} left</p>
                </div>
                <div class="space-y-2">
                  <Label for="vm-mem">Memory (GB)</Label>
                  <Input id="vm-mem" v-model="form.memory_gb" type="number" min="0" step="any" inputmode="decimal" />
                  <p class="font-mono text-xs text-muted-foreground">{{ fmtMiB(memRemaining) }} left</p>
                </div>
              </div>

              <div class="space-y-2">
                <Label for="vm-disk">Disk size (GB)</Label>
                <Input id="vm-disk" v-model="form.disk_gb" type="number" min="0" step="any" inputmode="decimal" placeholder="5" aria-describedby="vm-disk-hint" />
                <p id="vm-disk-hint" class="text-xs text-muted-foreground">
                  Size of this VM's disk. The guest still has to grow its own filesystem to use the space.
                </p>
                <p class="font-mono text-xs text-muted-foreground">{{ fmtMiB(diskRemaining) }} left</p>
              </div>

              <div class="space-y-2">
                <Label id="vm-disk-backend-label">Disk storage</Label>
                <div class="flex flex-wrap gap-2" role="radiogroup" aria-labelledby="vm-disk-backend-label">
                  <Button
                    v-for="b in diskBackendChoices"
                    :key="b"
                    type="button"
                    size="sm"
                    role="radio"
                    :aria-checked="form.disk_backend === b"
                    :variant="form.disk_backend === b ? 'default' : 'outline'"
                    @click="form.disk_backend = b"
                  >
                    {{ diskBackendLabels[b] }}
                  </Button>
                </div>
                <p class="text-xs text-muted-foreground">
                  <template v-if="form.disk_backend === 'fsx'">
                    The whole disk lives on its own network volume, independent of the host. The first VM from an
                    OS image takes a few minutes longer while its image is prepared.
                  </template>
                  <template v-else>
                    The disk is a file on the host this VM runs on.
                  </template>
                </p>
              </div>

              <div class="space-y-2">
                <Label for="vm-ttl">TTL (seconds)</Label>
                <Input
                  id="vm-ttl"
                  v-model="form.ttl_seconds"
                  type="number"
                  min="0"
                  step="1"
                  inputmode="numeric"
                  aria-describedby="vm-ttl-hint"
                />
                <p id="vm-ttl-hint" class="text-xs text-muted-foreground">
                  0 means no limit. Anything else is a time to live in seconds: the VM is destroyed
                  automatically when it runs out and the disk goes with it. The clock starts now and
                  keeps running while the VM is stopped.
                </p>
              </div>

              <div v-if="!diskImage" class="space-y-2">
                <Label for="vm-kernel">Kernel</Label>
                <Popover v-model:open="kernelOpen">
                  <PopoverTrigger as-child>
                    <Button
                      id="vm-kernel"
                      type="button"
                      variant="outline"
                      role="combobox"
                      :aria-expanded="kernelOpen"
                      class="w-full justify-between font-mono text-xs font-normal"
                      :disabled="!kernels.length"
                    >
                      <span class="truncate">
                        {{ selectedKernel?.name ?? (kernels.length ? 'Choose a kernel' : 'No kernels available') }}
                      </span>
                      <ChevronsUpDown class="size-4 shrink-0 opacity-50" aria-hidden="true" />
                    </Button>
                  </PopoverTrigger>
                  <PopoverContent class="w-(--reka-popover-trigger-width) p-0">
                    <Command>
                      <CommandInput placeholder="Search kernels…" />
                      <CommandList>
                        <CommandEmpty>No kernel matches that.</CommandEmpty>
                        <CommandGroup>
                          <CommandItem
                            v-for="k in kernels"
                            :key="k.id"
                            :value="k.name"
                            class="gap-2"
                            @select="pickKernel(k.id)"
                          >
                            <Check
                              class="size-4 shrink-0"
                              :class="k.id === form.kernel_id ? 'opacity-100' : 'opacity-0'"
                              aria-hidden="true"
                            />
                            <span class="truncate font-mono text-xs">{{ k.name }}</span>
                            <span class="ml-auto shrink-0 font-mono text-xs text-muted-foreground">
                              {{ fmtBytes(k.size_bytes) }}
                            </span>
                          </CommandItem>
                        </CommandGroup>
                      </CommandList>
                    </Command>
                  </PopoverContent>
                </Popover>
                <p v-if="selectedKernel?.description" class="text-xs text-muted-foreground">
                  {{ selectedKernel.description }}
                </p>
                <p v-else-if="!kernels.length" class="text-xs text-muted-foreground">
                  {{ kernelsError ?? 'No kernels have been uploaded yet. Ask an admin to add one.' }}
                </p>
              </div>

              <div class="space-y-2">
                <Label for="vm-init-script">Init script <span class="font-normal text-muted-foreground">(optional)</span></Label>
                <Textarea
                  id="vm-init-script"
                  v-model="form.init_script"
                  rows="5"
                  class="font-mono text-xs"
                  spellcheck="false"
                  placeholder="#!/bin/sh&#10;apt-get update && apt-get install -y htop"
                  aria-describedby="vm-init-script-hint"
                />
                <p id="vm-init-script-hint" class="text-xs text-muted-foreground">
                  Runs once as root on the first boot, in the background. Output goes to
                  <span class="font-mono">/var/log/dummie-init.log</span>. It can only reach the
                  destinations allowed below, and it is stored with the VM, so keep secrets out of it.
                </p>
              </div>

              <div class="space-y-3 border-t border-border pt-4">
                <div class="flex flex-wrap items-start justify-between gap-3">
                  <div>
                    <p class="text-sm font-medium">Allowed destinations</p>
                    <p class="mt-1 text-xs text-muted-foreground">
                      Everything this VM may reach. Leave empty and it reaches nothing until you
                      allow something — you can add these later too.
                    </p>
                  </div>
                  <Button
                    type="button"
                    variant="outline"
                    size="sm"
                    class="font-mono text-xs"
                    :disabled="targets.length >= maxTargets"
                    @click="addTargetRow"
                  >
                    <Plus class="size-4" aria-hidden="true" />
                    Add
                  </Button>
                </div>

                <TargetFormRow
                  v-for="(t, i) in targets"
                  :key="i"
                  v-model="targets[i]!"
                  :index="i"
                  @remove="removeTargetRow(i)"
                />

                <div v-if="groups.length" class="space-y-2">
                  <Label for="vm-groups">Destination groups</Label>
                  <GroupPicker id="vm-groups" v-model="pickedGroups" :groups="groups" />
                </div>
              </div>

              <div v-if="recipeIntegrations.length" class="space-y-2 border-t border-border pt-4">
                <p class="text-sm font-medium">Integrations</p>
                <div class="flex flex-wrap gap-1.5">
                  <Badge v-for="ri in recipeIntegrations" :key="ri.id" variant="secondary" class="gap-1 font-mono text-xs font-normal">
                    {{ ri.name }}{{ ri.repos?.length ? ` · ${ri.repos.join(', ')}` : '' }}
                    <button
                      type="button"
                      class="ml-0.5 rounded-sm opacity-70 hover:opacity-100 focus-visible:outline-2 focus-visible:outline-ring"
                      :aria-label="`Leave out ${ri.name}`"
                      @click="recipeIntegrations = recipeIntegrations.filter(x => x.id !== ri.id)"
                    >
                      <X class="size-3" aria-hidden="true" />
                    </button>
                  </Badge>
                </div>
              </div>

              <p v-if="wouldExceed" class="text-sm text-destructive">
                This is more than your remaining allowance.
              </p>
              <FormError id="create-vm-error" :message="createError" />

              <DialogFooter>
                <DialogClose as-child>
                  <Button type="button" variant="outline" class="font-mono text-xs">Cancel</Button>
                </DialogClose>
                <Button type="submit" class="font-mono text-xs" :disabled="creating || wouldExceed">
                  {{ creating ? 'Creating…' : 'Create' }}
                </Button>
              </DialogFooter>
            </form>
          </DialogContent>
        </Dialog>
      </div>
    </div>

    <div class="mt-6 grid gap-4 sm:grid-cols-3">
      <div class="rounded-lg border border-border p-4">
        <p class="eyebrow text-muted-foreground">vCPU</p>
        <p v-if="quota" class="mt-1 font-mono text-lg">
          {{ quota.vcpu_used }} <span class="text-muted-foreground">/ {{ quota.vcpu_limit }}</span>
        </p>
        <Skeleton v-else class="mt-1 h-7 w-20" aria-hidden="true" />
      </div>
      <div class="rounded-lg border border-border p-4">
        <p class="eyebrow text-muted-foreground">Memory</p>
        <p v-if="quota" class="mt-1 font-mono text-lg">
          {{ fmtMiB(quota.memory_used_mib) }} <span class="text-muted-foreground">/ {{ fmtMiB(quota.memory_limit_mib) }}</span>
        </p>
        <Skeleton v-else class="mt-1 h-7 w-28" aria-hidden="true" />
      </div>
      <div class="rounded-lg border border-border p-4">
        <p class="eyebrow text-muted-foreground">Disk</p>
        <p v-if="quota" class="mt-1 font-mono text-lg">
          {{ fmtMiB(quota.disk_used_mib) }} <span class="text-muted-foreground">/ {{ fmtMiB(quota.disk_limit_mib) }}</span>
        </p>
        <Skeleton v-else class="mt-1 h-7 w-28" aria-hidden="true" />
      </div>
    </div>

    <Alert v-if="!hasPublicKey && !loading" class="mt-4">
      <AlertTitle>No SSH public key on your profile</AlertTitle>
      <AlertDescription>
        You can still create VMs and reach them through the web console. SSH needs a key on file.
        <NuxtLink
          to="/settings"
          class="text-primary-text underline decoration-primary-text/40 underline-offset-4 transition-colors hover:decoration-primary-text focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
        >
          Add it in Settings
        </NuxtLink>.
      </AlertDescription>
    </Alert>

    <Alert v-if="atCapacity && !loading" class="mt-4">
      <AlertTitle>Allowance fully used</AlertTitle>
      <AlertDescription>
        Delete a VM to free capacity, or ask an admin to raise your limit.
      </AlertDescription>
    </Alert>

    <Alert v-if="error" variant="destructive" class="mt-4">
      <AlertTitle>Could not load your VMs</AlertTitle>
      <AlertDescription>{{ error }}</AlertDescription>
    </Alert>

    <Alert v-if="actionError" variant="destructive" class="mt-4">
      <AlertTitle>Action failed</AlertTitle>
      <AlertDescription>{{ actionError }}</AlertDescription>
    </Alert>

    <DataTable
      label="Your VMs"
      :columns="columns"
      :loading="loading"
      :loading-rows="3"
      loading-label="Loading your VMs…"
      :empty="!items.length"
      class="mt-6"
    >
      <template #empty>
        You have no VMs yet.
      </template>
      <TableRow v-for="v in items" :key="v.id">
        <TableCell>
          <NuxtLink
            :to="`/vms/${v.id}`"
            class="font-mono text-primary-text underline decoration-primary-text/40 underline-offset-4 transition-colors hover:decoration-primary-text focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
            :aria-label="`View details for ${v.name || v.vm_id || 'this VM'}`"
          >
            {{ v.name || v.vm_id || '—' }}
          </NuxtLink>
          <span v-if="v.shared" class="mt-1 block font-mono text-xs text-muted-foreground">
            shared by {{ v.created_by_username || 'a deleted user' }}
          </span>
          <span v-if="v.status === 'failed' && v.last_error" class="mt-1 block text-xs text-destructive">
            {{ v.last_error }}
          </span>
          <span v-if="v.expires_at && v.status !== 'gone'" class="mt-1 block font-mono text-xs text-muted-foreground">
            {{ expiryLabel(v.expires_at) }}
          </span>
        </TableCell>
        <TableCell>
          <Badge :variant="statusVariant[v.status]" class="font-mono">{{ v.status }}</Badge>
        </TableCell>
        <TableCell class="font-mono text-muted-foreground">
          {{ v.cpus }} vCPU · {{ fmtMiB(v.memory_mib) }}
        </TableCell>
        <TableCell class="font-mono text-muted-foreground">
          {{ v.disk_mib ? fmtMiB(v.disk_mib) : '—' }}
        </TableCell>
        <TableCell class="font-mono text-muted-foreground">{{ v.ip || '—' }}</TableCell>
        <TableCell class="text-muted-foreground">{{ fmtDate(v.created_at) }}</TableCell>
        <TableCell>
          <Switch
            :model-value="isRunning(v)"
            :disabled="!switchable(v) || !!settling[v.id]"
            :aria-label="switchable(v)
              ? `${isRunning(v) ? 'Stop' : 'Start'} VM ${v.name || v.vm_id}`
              : `Cannot start or stop ${v.name || v.vm_id}: it is ${v.status}`"
            @update:model-value="(run: boolean) => toggleRunning(v, run)"
          />
        </TableCell>
        <TableCell class="text-right">
          <div class="flex justify-end gap-1">
            <Button
              variant="ghost"
              size="icon"
              :disabled="!copyable(v) || !!blockedReason"
              :aria-label="!copyable(v)
                ? `Cannot copy ${v.name || v.vm_id}: it was created on its host, not here`
                : blockedReason ?? `Copy ${v.name || v.vm_id} as a template for a new VM`"
              @click="openCopy(v)"
            >
              <Copy class="size-4" aria-hidden="true" />
            </Button>
            <Button
              v-if="!v.shared"
              variant="ghost"
              size="icon"
              class="text-destructive hover:text-destructive"
              :disabled="!deletable(v) || deleting.includes(v.id)"
              :aria-label="!deletable(v)
                ? `Cannot delete ${v.name || v.vm_id}: it is still being created`
                : deleting.includes(v.id)
                  ? `Deleting ${v.name || v.vm_id}`
                  : `Delete VM ${v.name || v.vm_id}`"
              @click="toDelete = v"
            >
              <Trash2 class="size-4" aria-hidden="true" />
            </Button>
          </div>
        </TableCell>
      </TableRow>
    </DataTable>

    <Dialog :open="!!toDelete" @update:open="(v: boolean) => { if (!v) toDelete = null }">
      <DialogContent>
        <DialogHeader>
          <DialogTitle>Delete VM</DialogTitle>
          <DialogDescription>
            <span class="font-mono text-foreground">{{ toDelete?.name || toDelete?.vm_id }}</span>
            is shut down, its disk is deleted on the host, and its record here goes
            with it. This cannot be undone. The capacity it holds is returned to your
            allowance.
          </DialogDescription>
        </DialogHeader>
        <FormError id="delete-vm-error" :message="actionError" />
        <DialogFooter>
          <DialogClose as-child>
            <Button type="button" variant="outline" class="font-mono text-xs">Cancel</Button>
          </DialogClose>
          <Button variant="destructive" class="font-mono text-xs" :disabled="working" @click="confirmDelete">
            {{ working ? 'Deleting…' : 'Delete' }}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  </div>
</template>
