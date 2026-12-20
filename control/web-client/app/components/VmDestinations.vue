<script setup lang="ts">
// The VM's allowed and denied destinations, shared by /vms/[id] and the agent's
// network tab; it loads and edits them on its own.
import { createReusableTemplate } from '@vueuse/core'
import { Check, ClockPlus, Globe, Layers, Pencil, Pin, Plus, RefreshCw, ScanSearch, Trash2 } from '@lucide/vue'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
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
import { Label } from '@/components/ui/label'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { Skeleton } from '@/components/ui/skeleton'
import { TableCell, TableRow } from '@/components/ui/table'
import { Tooltip, TooltipContent, TooltipProvider, TooltipTrigger } from '@/components/ui/tooltip'
import {
  applyPreset,
  blankTarget,
  deniedCovered,
  deniedKey,
  deniedParent,
  destinationPlaceholder as destinationPlaceholderFor,
  domainPortChoices,
  everywhere,
  groupEntriesAsTargets,
  isEverywhere,
  matchSummary as matchSummaryFor,
  portPresets,
  presetWarning as presetWarningFor,
  resetForKind,
  targetToForm,
  tempAllowPayload,
  toTargetPayload,
} from '@/lib/targets'
import type { DeniedAttempt, DestinationGroup, TargetActivity, TargetRecord, VmGroup } from '@/lib/targets'
import type { DataTableColumn } from '@/lib/table'

const props = defineProps<{ vmId: string }>()

const { authFetch } = useAuth()
const id = computed(() => props.vmId)

const targets = ref<TargetRecord[]>([])
const vmGroups = ref<VmGroup[]>([])
const allTargets = computed(() => [...targets.value, ...groupEntriesAsTargets(vmGroups.value)])
const denied = ref<DeniedAttempt[]>([])
const deniedAvailable = ref(true)
const deniedRecording = ref({ packets: false, lookups: false })
const activity = ref(new Map<string, TargetActivity>())
const activityAvailable = ref(false)
const activityWindowSeconds = ref(0)
const shownHosts = 3
const expandedHosts = ref(new Set<string>())
const loadError = ref<string | null>(null)

async function readMessage(res: Response): Promise<string | null> {
  try {
    const b = await res.json()
    return typeof b?.message === 'string' ? b.message : null
  }
  catch {
    return null
  }
}

const allowEverythingEnabled = ref(false)

async function loadFeatures() {
  const res = await authFetch('/vms/features').catch(() => null)
  if (res?.ok) allowEverythingEnabled.value = !!(await res.json()).allow_everything
}

async function load() {
  loadError.value = null
  loadDenied()
  loadFeatures()
  try {
    await loadTargets()
  }
  catch (e) {
    loadError.value = e instanceof Error ? e.message : 'Could not load the allowed destinations'
  }
}
onMounted(load)

const nowMs = ref(Date.now())
let ttlClock: ReturnType<typeof setInterval> | null = null
onMounted(() => {
  ttlClock = setInterval(() => { nowMs.value = Date.now() }, 10_000)
})
onBeforeUnmount(() => {
  if (ttlClock) clearInterval(ttlClock)
})

function timeLeft(s: string) {
  if (!s) return ''
  const at = new Date(s).getTime()
  if (Number.isNaN(at)) return ''
  const left = at - nowMs.value
  if (left <= 0) return 'overdue'
  const mins = Math.round(left / 60_000)
  if (mins < 60) return `${Math.max(1, mins)}m`
  const hours = Math.round(mins / 60)
  return hours < 24 ? `${hours}h` : `${Math.round(hours / 24)}d`
}

const deniedColumns: DataTableColumn[] = [
  { key: 'destination', label: 'Destination' },
  { key: 'attempts', label: 'Attempts', align: 'right' },
  { key: 'last_seen', label: 'Last blocked at', align: 'right' },
  { key: 'actions', label: '', align: 'right' },
]

const targetColumns: DataTableColumn[] = [
  { key: 'destination', label: 'Destination' },
  { key: 'last_connected', label: 'Last connected' },
  { key: 'expires', label: 'Expires' },
  { key: 'ports', label: 'Ports' },
  { key: 'matched', label: 'Matched on' },
  { key: 'transport', label: 'Transport' },
  { key: 'note', label: 'Note' },
  { key: 'actions', label: 'Actions', align: 'right' },
]



function fmtShortDate(s: string) {
  if (!s) return '—'
  const d = new Date(s)
  if (Number.isNaN(d.getTime())) return s
  const date = `${d.getDate()} ${d.toLocaleString(undefined, { month: 'short' })}`
  return `${date}, ${d.toLocaleTimeString(undefined, { hour: '2-digit', minute: '2-digit', hour12: false })}`
}


async function loadTargets() {
  const res = await authFetch(`/vms/${id.value}/targets`)
  if (!res.ok) throw new Error((await readMessage(res)) || `HTTP ${res.status}`)
  const data = await res.json()
  targets.value = data.items ?? []
  vmGroups.value = data.groups ?? []
  loadActivity()
}

async function loadActivity() {
  const res = await authFetch(`/vms/${id.value}/connected`).catch(() => null)
  const data = res?.ok ? await res.json() : null
  activityAvailable.value = data?.available ?? false
  activityWindowSeconds.value = data?.window_seconds ?? 0
  activity.value = new Map((data?.items ?? []).map((a: TargetActivity) => [a.target_id, a]))
}

function lastConnected(t: { id: string }) {
  const at = activity.value.get(t.id)?.last_connected
  if (at) return timeAgo(at)
  return activityWindowSeconds.value < 7 * 86_400 - 60 ? 'never' : 'not in 7 days'
}

function visibleHosts(t: TargetRecord) {
  const hosts = activity.value.get(t.id)?.hosts.filter(h => h.host !== t.destination) ?? []
  return expandedHosts.value.has(t.id) ? hosts : hosts.slice(0, shownHosts)
}

function hiddenHostCount(t: TargetRecord) {
  const n = activity.value.get(t.id)?.hosts.filter(h => h.host !== t.destination).length ?? 0
  return expandedHosts.value.has(t.id) ? 0 : Math.max(0, n - shownHosts)
}

const deniedLoading = ref(true)
const deniedFirstLoad = ref(true)

const deniedWindows = [
  { value: '300', label: 'Last 5 minutes' },
  { value: '900', label: 'Last 15 minutes' },
  { value: '3600', label: 'Last hour' },
  { value: '21600', label: 'Last 6 hours' },
  { value: '86400', label: 'Last 24 hours' },
  { value: '604800', label: 'Last 7 days' },
]

const deniedSeconds = ref('604800')

async function loadDenied() {
  deniedLoading.value = true
  try {
    const seconds = Number(deniedSeconds.value)
    const query = deniedSeconds.value && Number.isFinite(seconds) && seconds >= 1
      ? `?seconds=${Math.floor(seconds)}`
      : ''
    const res = await authFetch(`/vms/${id.value}/denied${query}`)
    if (!res.ok) throw new Error(`HTTP ${res.status}`)
    const data = await res.json()
    denied.value = data.items ?? []
    deniedAvailable.value = data.available ?? false
    deniedRecording.value = data.recording ?? { packets: false, lookups: false }
  }
  catch {
    denied.value = []
    deniedAvailable.value = false
    deniedRecording.value = { packets: false, lookups: false }
  }
  finally {
    deniedLoading.value = false
    deniedFirstLoad.value = false
  }
}

const deniedRefreshing = ref(false)

async function refreshDenied() {
  if (deniedRefreshing.value) return
  deniedRefreshing.value = true
  const started = Date.now()
  try {
    await loadDenied()
  }
  finally {
    const shown = Date.now() - started
    if (shown < 450) {
      await new Promise(resolve => setTimeout(resolve, 450 - shown))
    }
    deniedRefreshing.value = false
  }
}

const targetsRefreshing = ref(false)

async function refreshTargets() {
  if (targetsRefreshing.value) return
  targetsRefreshing.value = true
  loadError.value = null
  const started = Date.now()
  try {
    await loadTargets()
  }
  catch (e) {
    loadError.value = e instanceof Error ? e.message : 'Could not load the allowed destinations'
  }
  finally {
    const shown = Date.now() - started
    if (shown < 450) {
      await new Promise(resolve => setTimeout(resolve, 450 - shown))
    }
    targetsRefreshing.value = false
  }
}

function refreshAll() {
  void Promise.all([refreshTargets(), refreshDenied()])
}

const addOpen = ref(false)
const adding = ref(false)
const addError = ref<string | null>(null)
const editingId = ref<string | null>(null)
const form = reactive(blankTarget())

function resetTargetForm() {
  Object.assign(form, blankTarget())
  editingId.value = null
  addError.value = null
}

function remainingSeconds(expiresAt: string) {
  if (!expiresAt) return 0
  const at = new Date(expiresAt).getTime()
  if (Number.isNaN(at)) return 0
  return Math.max(0, Math.round((at - Date.now()) / 1000))
}

function openEditTarget(t: TargetRecord) {
  Object.assign(form, targetToForm(t, remainingSeconds(t.expires_at)))
  editingId.value = t.id
  addError.value = null
  addOpen.value = true
}

function onKindChange() {
  resetForKind(form)
}

function onPresetChange(key: string) {
  applyPreset(form, key)
}

const destinationPlaceholder = computed(() => destinationPlaceholderFor(form.kind))
const matchSummary = computed(() => matchSummaryFor(form.kind))
const presetWarning = computed(() => presetWarningFor(form.preset))

async function saveTarget() {
  const problem = ttlProblem(form.ttl_seconds)
  if (problem) {
    addError.value = problem
    return
  }
  adding.value = true
  addError.value = null
  const target = editingId.value
  try {
    const res = await authFetch(
      target ? `/vms/${id.value}/targets/${target}` : `/vms/${id.value}/targets`,
      {
        method: target ? 'PUT' : 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(toTargetPayload(form)),
      },
    )
    if (!res.ok) throw new Error((await readMessage(res)) || `HTTP ${res.status}`)
    addOpen.value = false
    resetTargetForm()
    await loadTargets()
  }
  catch (e) {
    addError.value = e instanceof Error
      ? e.message
      : `Could not ${target ? 'save' : 'add'} the destination`
  }
  finally {
    adding.value = false
  }
}

function deniedDestination(d: DeniedAttempt) {
  return d.domain || d.address || '—'
}

const alreadyAllowed = computed(() => {
  const covered = new Map<DeniedAttempt, string | null>()
  for (const d of denied.value) {
    if (deniedCovered(d, allTargets.value)) covered.set(d, deniedParent(d, allTargets.value))
  }
  return covered
})

const deniedSorted = computed(() =>
  [...denied.value].sort((a, b) => Number(alreadyAllowed.value.has(a)) - Number(alreadyAllowed.value.has(b))))

const allowingDenied = ref<string | null>(null)
const allowDeniedError = ref<string | null>(null)

async function allowDenied(d: DeniedAttempt) {
  allowingDenied.value = deniedKey(d)
  allowDeniedError.value = null
  try {
    await postTarget(tempAllowPayload(d))
    await loadTargets()
  }
  catch (e) {
    allowDeniedError.value = e instanceof Error ? e.message : 'Could not allow the destination'
  }
  finally {
    allowingDenied.value = null
  }
}

const targetActionError = ref<string | null>(null)
const makingPermanent = ref<string | null>(null)

async function makePermanent(t: TargetRecord) {
  makingPermanent.value = t.id
  targetActionError.value = null
  try {
    const res = await authFetch(`/vms/${id.value}/targets/${t.id}`, {
      method: 'PUT',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(toTargetPayload(targetToForm(t, 0))),
    })
    if (!res.ok) throw new Error((await readMessage(res)) || `HTTP ${res.status}`)
    await loadTargets()
  }
  catch (e) {
    targetActionError.value = e instanceof Error ? e.message : 'Could not make the allowance permanent'
  }
  finally {
    makingPermanent.value = null
  }
}

function matchedOn(t: TargetRecord) {
  if (isEverywhere(t)) return 'everything — every name and address'
  if (t.kind === 'host') return 'resolved address'
  if (t.kind !== 'domain') return 'address'
  return t.ports === 'none' ? 'name — resolves only' : 'tls sni · http host'
}

function portsLabel(t: TargetRecord) {
  if (t.kind !== 'domain') return t.ports || 'any'
  return t.ports === 'none' ? 'none' : (t.ports || '443, 80')
}

const allowAll = computed(() => targets.value.find(isEverywhere) ?? null)
const openAllOpen = ref(false)
const openAllMinutes = ref('60')
const openAllNote = ref('')
const openingAll = ref(false)
const openAllError = ref<string | null>(null)

function resetOpenAllForm() {
  openAllMinutes.value = '60'
  openAllNote.value = ''
  openAllError.value = null
}

async function openEverything() {
  const problem = ttlMinutesProblem(openAllMinutes.value)
  if (problem) {
    openAllError.value = problem
    return
  }
  const ttl = Number(openAllMinutes.value) * 60
  openingAll.value = true
  openAllError.value = null
  try {
    await postTarget({
      kind: 'ip',
      destination: everywhere,
      transport: 'any',
      ports: '',
      note: openAllNote.value.trim() || 'temporarily allowed everything',
      ttl_seconds: ttl,
    })
    openAllOpen.value = false
    resetOpenAllForm()
    await loadTargets()
  }
  catch (e) {
    openAllError.value = e instanceof Error ? e.message : 'Could not open the policy'
  }
  finally {
    openingAll.value = false
  }
}

const resolveOpen = ref(false)
const resolveHost = ref('')
const resolvePreset = ref('ssh')
const resolveTransport = ref('tcp')
const resolvePorts = ref('')
const resolving = ref(false)
const resolveError = ref<string | null>(null)
const resolveAddresses = ref<string[]>([])
const resolveChosen = ref<string[]>([])
const resolveTruncated = ref(false)
const addingResolved = ref(false)
const resolveTTL = ref('0')

function resetResolveForm() {
  resolveHost.value = ''
  resolvePreset.value = 'ssh'
  resolveTransport.value = 'tcp'
  resolvePorts.value = ''
  resolveError.value = null
  resolveAddresses.value = []
  resolveChosen.value = []
  resolveTruncated.value = false
  resolveTTL.value = '0'
}


function ttlProblem(raw: string) {
  const ttl = Number(raw)
  if (!Number.isInteger(ttl) || ttl < 0) return 'TTL must be a whole number of seconds, or 0 for no limit.'
  if (ttl > 0 && ttl < 10) return 'A TTL must be at least 10 seconds. Use 0 for no limit.'
  if (ttl > 30 * 24 * 3600) return 'A TTL must be at most 30 days (2592000 seconds).'
  return null
}

function ttlMinutesProblem(raw: string) {
  const mins = Number(raw)
  if (!Number.isInteger(mins) || mins < 1) return 'TTL must be a whole number of minutes, at least 1.'
  if (mins > 30 * 24 * 60) return 'A TTL must be at most 30 days (43200 minutes).'
  return null
}


function timeAgo(s: string) {
  if (!s) return '—'
  const at = new Date(s).getTime()
  if (Number.isNaN(at)) return s
  const secs = Math.round((nowMs.value - at) / 1000)
  if (secs < 0 || secs >= 86_400) return fmtShortDate(s)
  if (secs < 10) return 'just now'
  if (secs < 60) return `${secs} seconds ago`
  const mins = Math.floor(secs / 60)
  if (mins < 60) return `${mins} ${mins === 1 ? 'min' : 'mins'} ago`
  const hours = Math.floor(mins / 60)
  return `${hours} ${hours === 1 ? 'hour' : 'hours'} ago`
}


const resolveSpec = computed(() => {
  const preset = portPresets.find(p => p.key === resolvePreset.value)
  if (preset && preset.key !== 'custom') {
    return {
      transport: preset.transport,
      ports: preset.ports,
      label: preset.label.replace(/ \(.*\)$/, ''),
    }
  }
  const transport = resolveTransport.value
  const ports = transport === 'icmp' ? '' : resolvePorts.value
  return {
    transport,
    ports,
    label: transport === 'icmp' ? 'ping' : `${transport} ${ports || 'any port'}`,
  }
})

async function lookupHost() {
  resolving.value = true
  resolveError.value = null
  resolveAddresses.value = []
  resolveChosen.value = []
  try {
    const res = await authFetch(`/vms/${id.value}/targets/resolve`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ host: resolveHost.value }),
    })
    if (!res.ok) throw new Error((await readMessage(res)) || `HTTP ${res.status}`)
    const data = await res.json()
    resolveAddresses.value = data.addresses ?? []
    resolveChosen.value = [...resolveAddresses.value]
    resolveTruncated.value = data.truncated ?? false
    if (data.error) resolveError.value = data.error
    else if (!resolveAddresses.value.length) resolveError.value = 'That name has no IPv4 addresses.'
  }
  catch (e) {
    resolveError.value = e instanceof Error ? e.message : 'Could not resolve that name'
  }
  finally {
    resolving.value = false
  }
}

function toggleResolved(addr: string, on: boolean) {
  resolveChosen.value = on
    ? [...resolveChosen.value, addr]
    : resolveChosen.value.filter(a => a !== addr)
}

async function postTarget(body: Record<string, string | number>) {
  const res = await authFetch(`/vms/${id.value}/targets`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(body),
  })
  if (!res.ok && res.status !== 409) {
    throw new Error((await readMessage(res)) || `HTTP ${res.status}`)
  }
}

async function addResolved() {
  if (!resolveChosen.value.length) return
  const problem = ttlProblem(resolveTTL.value)
  if (problem) {
    resolveError.value = problem
    return
  }
  const spec = resolveSpec.value
  addingResolved.value = true
  resolveError.value = null
  try {
    const ttl = Number(resolveTTL.value)
    await postTarget({
      kind: 'domain',
      destination: resolveHost.value,
      ports: 'none',
      note: `lookup for ${spec.label}`,
      ttl_seconds: ttl,
    })
    for (const addr of resolveChosen.value) {
      await postTarget({
        kind: 'ip',
        destination: addr,
        transport: spec.transport,
        ports: spec.ports,
        note: `${resolveHost.value} — ${spec.label}`,
        ttl_seconds: ttl,
      })
    }
    resolveOpen.value = false
    resetResolveForm()
    await loadTargets()
  }
  catch (e) {
    resolveError.value = e instanceof Error ? e.message : 'Could not record the destinations'
  }
  finally {
    addingResolved.value = false
  }
}

const groupOpen = ref(false)
const availableGroups = ref<DestinationGroup[]>([])
const groupsLoadError = ref<string | null>(null)
const pickedGroups = ref<string[]>([])
const groupTTL = ref('0')
const attachingGroup = ref(false)
const groupError = ref<string | null>(null)
const attachableGroups = computed(() =>
  availableGroups.value.filter(g => !vmGroups.value.some(a => a.group_id === g.id)))

async function loadAvailableGroups() {
  groupsLoadError.value = null
  try {
    const res = await authFetch('/destination-groups')
    if (!res.ok) throw new Error((await readMessage(res)) || `HTTP ${res.status}`)
    availableGroups.value = (await res.json()).items ?? []
  }
  catch (e) {
    groupsLoadError.value = e instanceof Error ? e.message : 'Could not load the destination groups'
  }
}
onMounted(loadAvailableGroups)

function resetGroupForm() {
  pickedGroups.value = []
  groupTTL.value = '0'
  groupError.value = null
}

function togglePickedGroup(groupId: string) {
  pickedGroups.value = pickedGroups.value.includes(groupId)
    ? pickedGroups.value.filter(g => g !== groupId)
    : [...pickedGroups.value, groupId]
}

async function attachGroup() {
  if (!pickedGroups.value.length) {
    groupError.value = 'Pick at least one group.'
    return
  }
  const problem = ttlProblem(groupTTL.value)
  if (problem) {
    groupError.value = problem
    return
  }
  attachingGroup.value = true
  groupError.value = null
  try {
    for (const groupId of [...pickedGroups.value]) {
      const res = await authFetch(`/vms/${id.value}/groups`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ group_id: groupId, ttl_seconds: Number(groupTTL.value) }),
      })
      if (!res.ok) throw new Error((await readMessage(res)) || `HTTP ${res.status}`)
      pickedGroups.value = pickedGroups.value.filter(g => g !== groupId)
    }
    groupOpen.value = false
    resetGroupForm()
    await loadTargets()
  }
  catch (e) {
    groupError.value = e instanceof Error ? e.message : 'Could not add the group'
    await loadTargets()
  }
  finally {
    attachingGroup.value = false
  }
}

async function makeGroupPermanent(g: VmGroup) {
  makingPermanent.value = g.id
  targetActionError.value = null
  try {
    const res = await authFetch(`/vms/${id.value}/groups/${g.id}`, {
      method: 'PUT',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ ttl_seconds: 0 }),
    })
    if (!res.ok) throw new Error((await readMessage(res)) || `HTTP ${res.status}`)
    await loadTargets()
  }
  catch (e) {
    targetActionError.value = e instanceof Error ? e.message : 'Could not make the group permanent'
  }
  finally {
    makingPermanent.value = null
  }
}

async function detachGroup(g: VmGroup) {
  removing.value = g.id
  targetActionError.value = null
  try {
    const res = await authFetch(`/vms/${id.value}/groups/${g.id}`, { method: 'DELETE' })
    if (!res.ok) throw new Error((await readMessage(res)) || `HTTP ${res.status}`)
    await loadTargets()
  }
  catch (e) {
    targetActionError.value = e instanceof Error ? e.message : 'Could not remove the group'
  }
  finally {
    removing.value = null
  }
}

function groupHosts(g: VmGroup) {
  const own = new Set(g.entries.map(e => e.destination))
  const hosts = activity.value.get(g.id)?.hosts.filter(h => !own.has(h.host)) ?? []
  return expandedHosts.value.has(g.id) ? hosts : hosts.slice(0, shownHosts)
}

function hiddenGroupHostCount(g: VmGroup) {
  const own = new Set(g.entries.map(e => e.destination))
  const n = activity.value.get(g.id)?.hosts.filter(h => !own.has(h.host)).length ?? 0
  return expandedHosts.value.has(g.id) ? 0 : Math.max(0, n - shownHosts)
}

const removing = ref<string | null>(null)

async function removeTarget(t: TargetRecord) {
  removing.value = t.id
  targetActionError.value = null
  try {
    const res = await authFetch(`/vms/${id.value}/targets/${t.id}`, { method: 'DELETE' })
    if (!res.ok) throw new Error((await readMessage(res)) || `HTTP ${res.status}`)
    await loadTargets()
  }
  catch (e) {
    targetActionError.value = e instanceof Error ? e.message : 'Could not remove the destination'
  }
  finally {
    removing.value = null
  }
}

const [DefineHosts, HostList] = createReusableTemplate<{ hosts: TargetActivity['hosts'], hidden: number, rowId: string }>()
const [DefineGroupActions, GroupActions] = createReusableTemplate<{ g: VmGroup }>()
const [DefineTargetActions, TargetActions] = createReusableTemplate<{ t: TargetRecord }>()

function targetMeta(t: TargetRecord) {
  const parts = [matchedOn(t)]
  const ports = portsLabel(t)
  parts.push(t.transport ? `${t.transport} ${ports}` : `ports ${ports}`)
  if (activityAvailable.value) parts.push(`last connected ${lastConnected(t)}`)
  return parts.join(' · ')
}

function groupMeta(g: VmGroup) {
  const parts = [`group · ${g.entries.length} ${g.entries.length === 1 ? 'entry' : 'entries'}`]
  if (activityAvailable.value) parts.push(`last connected ${lastConnected(g)}`)
  return parts.join(' · ')
}
</script>

<template>
  <div class="@container flex flex-col gap-4">
  <TooltipProvider :delay-duration="150">
  <DefineHosts v-slot="{ hosts, hidden, rowId }">
    <ul v-if="hosts.length" class="mt-1 space-y-0.5 text-xs text-muted-foreground">
      <li v-for="h in hosts" :key="h.host" class="[overflow-wrap:anywhere]">
        {{ h.host }} <span class="whitespace-nowrap">· {{ timeAgo(h.last_seen) }}</span>
      </li>
      <li v-if="hidden">
        <button type="button" class="underline-offset-2 hover:underline" @click="expandedHosts.add(rowId)">
          +{{ hidden }} more
        </button>
      </li>
    </ul>
  </DefineHosts>

  <DefineGroupActions v-slot="{ g }">
    <div v-if="timeLeft(g.expires_at) !== 'overdue'" class="flex shrink-0 items-center justify-end gap-0.5 @md:gap-1">
      <Tooltip v-if="g.expires_at">
        <TooltipTrigger as-child>
          <Button
            variant="ghost"
            size="icon-sm"
            class="size-7 @md:size-8"
            :disabled="makingPermanent === g.id"
            :aria-label="`Keep group ${g.name} permanently`"
            @click="makeGroupPermanent(g)"
          >
            <Pin :class="['size-4', makingPermanent === g.id && 'animate-pulse']" aria-hidden="true" />
          </Button>
        </TooltipTrigger>
        <TooltipContent>Keep permanently</TooltipContent>
      </Tooltip>
      <Tooltip>
        <TooltipTrigger as-child>
          <Button
            variant="ghost"
            size="icon-sm"
            class="size-7 text-destructive hover:text-destructive @md:size-8"
            :disabled="removing === g.id"
            :aria-label="`Remove group ${g.name}`"
            @click="detachGroup(g)"
          >
            <Trash2 :class="['size-4', removing === g.id && 'animate-pulse']" aria-hidden="true" />
          </Button>
        </TooltipTrigger>
        <TooltipContent>Remove</TooltipContent>
      </Tooltip>
    </div>
  </DefineGroupActions>

  <DefineTargetActions v-slot="{ t }">
    <div v-if="timeLeft(t.expires_at) !== 'overdue'" class="flex shrink-0 items-center justify-end gap-0.5 @md:gap-1">
      <Tooltip v-if="t.expires_at">
        <TooltipTrigger as-child>
          <Button
            variant="ghost"
            size="icon-sm"
            class="size-7 @md:size-8"
            :disabled="makingPermanent === t.id"
            :aria-label="`Allow ${t.destination} permanently`"
            @click="makePermanent(t)"
          >
            <Pin :class="['size-4', makingPermanent === t.id && 'animate-pulse']" aria-hidden="true" />
          </Button>
        </TooltipTrigger>
        <TooltipContent>Allow permanently</TooltipContent>
      </Tooltip>
      <Tooltip>
        <TooltipTrigger as-child>
          <Button
            variant="ghost"
            size="icon-sm"
            class="size-7 @md:size-8"
            :aria-label="`Edit destination ${t.destination}`"
            @click="openEditTarget(t)"
          >
            <Pencil class="size-4" aria-hidden="true" />
          </Button>
        </TooltipTrigger>
        <TooltipContent>Edit</TooltipContent>
      </Tooltip>
      <Tooltip>
        <TooltipTrigger as-child>
          <Button
            variant="ghost"
            size="icon-sm"
            class="size-7 text-destructive hover:text-destructive @md:size-8"
            :disabled="removing === t.id"
            :aria-label="`Remove destination ${t.destination}`"
            @click="removeTarget(t)"
          >
            <Trash2 :class="['size-4', removing === t.id && 'animate-pulse']" aria-hidden="true" />
          </Button>
        </TooltipTrigger>
        <TooltipContent>Remove</TooltipContent>
      </Tooltip>
    </div>
  </DefineTargetActions>

    <section aria-labelledby="targets-heading" class="rounded-lg border border-border">
      <div class="grid grid-cols-[minmax(0,1fr)_auto] items-center gap-x-2 gap-y-3 p-3 @md:p-4 @3xl:grid-cols-[minmax(0,1fr)_auto_auto_auto]">
        <h2 id="targets-heading" class="col-start-1 row-start-1 text-sm font-semibold">Allowed destinations</h2>
        <div class="col-start-1 row-start-2 flex flex-wrap items-center gap-1.5 @md:gap-2 @3xl:col-start-2 @3xl:row-start-1">
        <Dialog v-if="!allowAll && allowEverythingEnabled" v-model:open="openAllOpen" @update:open="(v: boolean) => !v && resetOpenAllForm()">
          <Tooltip>
            <TooltipTrigger as-child>
              <Button size="sm" variant="outline" class="w-8 font-mono text-xs has-[>svg]:px-0 @md:w-auto @md:has-[>svg]:px-2.5" aria-label="Allow everything for a while" @click="resetOpenAllForm(); openAllOpen = true">
                <Globe class="size-4" aria-hidden="true" />
                <span class="sr-only @md:not-sr-only">Allow everything</span>
              </Button>
            </TooltipTrigger>
            <TooltipContent>Allow everything for a while</TooltipContent>
          </Tooltip>
          <DialogContent>
            <DialogHeader>
              <DialogTitle>Allow everything for a while</DialogTitle>
              <DialogDescription>
                Records {{ everywhere }} on every transport, which takes this VM off the allowlist
                altogether: every address is reachable and every name resolves, DNS included. It is
                withdrawn automatically when the TTL runs out.
              </DialogDescription>
            </DialogHeader>

            <form class="space-y-4" :aria-busy="openingAll" @submit.prevent="openEverything">
              <div class="space-y-2">
                <Label for="oa-ttl">TTL (minutes)</Label>
                <Input
                  id="oa-ttl"
                  v-model="openAllMinutes"
                  type="number"
                  min="1"
                  max="43200"
                  step="1"
                  inputmode="numeric"
                  required
                  aria-describedby="oa-ttl-hint"
                />
                <p id="oa-ttl-hint" class="text-xs text-muted-foreground">
                  Required here — this button will not leave a VM open forever. Removing the
                  {{ everywhere }} row closes it again sooner.
                </p>
              </div>
              <div class="space-y-2">
                <Label for="oa-note">Note</Label>
                <Input id="oa-note" v-model="openAllNote" placeholder="why this is needed" />
              </div>

              <FormError id="open-all-error" :message="openAllError" />

              <DialogFooter>
                <DialogClose as-child>
                  <Button type="button" variant="outline" class="font-mono text-xs">Cancel</Button>
                </DialogClose>
                <Button type="submit" class="font-mono text-xs" :disabled="openingAll">
                  {{ openingAll ? 'Opening…' : 'Allow everything' }}
                </Button>
              </DialogFooter>
            </form>
          </DialogContent>
        </Dialog>

        <Dialog v-model:open="resolveOpen" @update:open="(v: boolean) => !v && resetResolveForm()">
          <Tooltip>
            <TooltipTrigger as-child>
              <Button size="sm" variant="outline" class="w-8 font-mono text-xs has-[>svg]:px-0 @md:w-auto @md:has-[>svg]:px-2.5" aria-label="Allow a hostname on another port" @click="resolveOpen = true">
                <ScanSearch class="size-4" aria-hidden="true" />
                <span class="sr-only @md:not-sr-only">From a hostname</span>
              </Button>
            </TooltipTrigger>
            <TooltipContent>Allow a hostname on another port</TooltipContent>
          </Tooltip>
          <DialogContent>
            <DialogHeader>
              <DialogTitle>Allow a hostname on another port</DialogTitle>
              <DialogDescription>
                For anything that is not https or http. The name is resolved now and its addresses
                are recorded, because ssh and the rest carry no hostname for the policy to check.
              </DialogDescription>
            </DialogHeader>

            <form class="space-y-4" :aria-busy="resolving || addingResolved" @submit.prevent="lookupHost">
              <div class="space-y-2">
                <Label for="r-host">Hostname</Label>
                <div class="flex gap-2">
                  <Input id="r-host" v-model="resolveHost" required placeholder="github.com" />
                  <Button type="submit" variant="outline" class="font-mono text-xs shrink-0" :disabled="resolving || !resolveHost">
                    {{ resolving ? 'Resolving…' : 'Resolve' }}
                  </Button>
                </div>
              </div>

              <div class="space-y-2">
                <Label for="r-preset">Protocol</Label>
                <Select v-model="resolvePreset">
                  <SelectTrigger id="r-preset" class="w-full">
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    <SelectItem v-for="p in portPresets" :key="p.key" :value="p.key">
                      {{ p.label }}
                    </SelectItem>
                  </SelectContent>
                </Select>
              </div>

              <div v-if="resolvePreset === 'custom'" class="grid gap-4 sm:grid-cols-2">
                <div class="space-y-2">
                  <Label for="r-transport">Transport</Label>
                  <Select v-model="resolveTransport">
                    <SelectTrigger id="r-transport" class="w-full">
                      <SelectValue />
                    </SelectTrigger>
                    <SelectContent>
                      <SelectItem value="tcp">tcp</SelectItem>
                      <SelectItem value="udp">udp</SelectItem>
                      <SelectItem value="icmp">icmp (ping)</SelectItem>
                      <SelectItem value="any">any</SelectItem>
                    </SelectContent>
                  </Select>
                </div>
                <div v-if="resolveTransport !== 'icmp'" class="space-y-2">
                  <Label for="r-ports">Ports</Label>
                  <Input id="r-ports" v-model="resolvePorts" placeholder="8080, 5000:5010" aria-describedby="r-ports-hint" />
                  <p id="r-ports-hint" class="text-xs text-muted-foreground">Empty means any port.</p>
                </div>
              </div>

              <div v-if="resolveAddresses.length" class="space-y-2">
                <p class="text-sm font-medium">Addresses</p>
                <div v-for="addr in resolveAddresses" :key="addr" class="flex items-center gap-2">
                  <Checkbox
                    :id="`r-addr-${addr}`"
                    :model-value="resolveChosen.includes(addr)"
                    @update:model-value="(v: boolean) => toggleResolved(addr, v)"
                  />
                  <Label :for="`r-addr-${addr}`" class="font-mono text-xs font-normal">{{ addr }}</Label>
                </div>
                <p class="text-xs text-muted-foreground">
                  These addresses are what the name answers with right now. If they change, this
                  list does not follow — the allowance will need editing.
                </p>
                <p v-if="resolveTruncated" class="text-xs text-muted-foreground">
                  The name returned more addresses than are shown. A name behind a large pool is
                  better allowed by its CIDR range, if its operator publishes one.
                </p>
              </div>

              <div class="space-y-2">
                <Label for="r-ttl">TTL (seconds)</Label>
                <Input
                  id="r-ttl"
                  v-model="resolveTTL"
                  type="number"
                  min="0"
                  step="1"
                  inputmode="numeric"
                  aria-describedby="r-ttl-hint"
                />
                <p id="r-ttl-hint" class="text-xs text-muted-foreground">
                  0 keeps these until you remove them. Anything else applies to every entry this
                  writes, the lookup included — an address that expired while its name stayed
                  resolvable would be half an allowance.
                </p>
              </div>

              <FormError id="resolve-error" :message="resolveError" />
            </form>

            <DialogFooter>
              <DialogClose as-child>
                <Button type="button" variant="outline" class="font-mono text-xs">Cancel</Button>
              </DialogClose>
              <Button
                type="button"
                class="font-mono text-xs"
                :disabled="addingResolved || !resolveChosen.length"
                @click="addResolved"
              >
                {{ addingResolved ? 'Adding…' : `Add ${resolveChosen.length || ''} entr${resolveChosen.length === 1 ? 'y' : 'ies'}` }}
              </Button>
            </DialogFooter>
          </DialogContent>
        </Dialog>

        <Dialog v-model:open="groupOpen" @update:open="(v: boolean) => !v && resetGroupForm()">
          <Tooltip>
            <TooltipTrigger as-child>
              <Button size="sm" variant="outline" class="w-8 font-mono text-xs has-[>svg]:px-0 @md:w-auto @md:has-[>svg]:px-2.5" aria-label="Add destination groups" @click="resetGroupForm(); loadAvailableGroups(); groupOpen = true">
                <Layers class="size-4" aria-hidden="true" />
                <span class="sr-only @md:not-sr-only">Add group</span>
              </Button>
            </TooltipTrigger>
            <TooltipContent>Add destination groups</TooltipContent>
          </Tooltip>
          <DialogContent>
            <DialogHeader>
              <DialogTitle>Add destination groups</DialogTitle>
              <DialogDescription>
                Allows every destination in the group. The group is kept by an admin, and this VM
                follows it as entries are added or removed.
              </DialogDescription>
            </DialogHeader>

            <FormError v-if="groupsLoadError" id="groups-load-error" :message="groupsLoadError" />
            <p v-else-if="!attachableGroups.length" class="text-sm text-muted-foreground">
              {{ availableGroups.length ? 'Every destination group is already on this VM.' : 'No destination groups have been set up yet. An admin can add them.' }}
            </p>
            <form v-else class="space-y-4" :aria-busy="attachingGroup" @submit.prevent="attachGroup">
              <Command class="h-auto rounded-md border border-border">
                <CommandInput placeholder="Search groups…" />
                <CommandList class="max-h-60">
                  <CommandEmpty>Nothing matches that.</CommandEmpty>
                  <CommandGroup>
                    <CommandItem
                      v-for="g in attachableGroups"
                      :key="g.id"
                      :value="`${g.name} ${g.entries.map(e => e.destination).join(' ')}`"
                      class="items-start gap-2"
                      @select="togglePickedGroup(g.id)"
                    >
                      <Check class="mt-0.5 size-4 shrink-0" :class="pickedGroups.includes(g.id) ? 'opacity-100' : 'opacity-0'" aria-hidden="true" />
                      <span class="min-w-0">
                        <span class="block font-mono text-xs">{{ g.name }}</span>
                        <span v-if="g.description" class="block text-xs text-muted-foreground">{{ g.description }}</span>
                        <span class="block font-mono text-xs break-all text-muted-foreground">
                          {{ g.entries.map(e => e.destination).join(', ') || 'empty' }}
                        </span>
                      </span>
                    </CommandItem>
                  </CommandGroup>
                </CommandList>
              </Command>

              <div class="space-y-2">
                <Label for="g-ttl">TTL (seconds)</Label>
                <Input
                  id="g-ttl"
                  v-model="groupTTL"
                  type="number"
                  min="0"
                  step="1"
                  inputmode="numeric"
                  aria-describedby="g-ttl-hint"
                />
                <p id="g-ttl-hint" class="text-xs text-muted-foreground">
                  0 keeps the group until you remove it. Anything else removes it for you when it
                  runs out.
                </p>
              </div>

              <FormError id="group-error" :message="groupError" />

              <DialogFooter>
                <DialogClose as-child>
                  <Button type="button" variant="outline" class="font-mono text-xs">Cancel</Button>
                </DialogClose>
                <Button type="submit" class="font-mono text-xs" :disabled="attachingGroup || !pickedGroups.length">
                  {{ attachingGroup ? 'Adding…' : pickedGroups.length > 1 ? `Add ${pickedGroups.length} groups` : 'Add group' }}
                </Button>
              </DialogFooter>
            </form>
          </DialogContent>
        </Dialog>
        </div>
        <Button
          variant="outline"
          size="sm"
          class="col-start-2 row-start-1 w-8 justify-self-end font-mono text-xs has-[>svg]:px-0 @md:w-auto @md:has-[>svg]:px-2.5 @3xl:col-start-3"
          :disabled="targetsRefreshing"
          aria-label="Refresh allowed and denied destinations"
          @click="refreshAll"
        >
          <RefreshCw :class="['size-4', targetsRefreshing && 'animate-spin']" aria-hidden="true" />
          <span class="sr-only @md:not-sr-only">Refresh</span>
        </Button>

        <Dialog v-model:open="addOpen" @update:open="(v: boolean) => !v && resetTargetForm()">
          <Button size="sm" class="col-start-2 row-start-2 justify-self-end font-mono text-xs @3xl:col-start-4 @3xl:row-start-1" @click="resetTargetForm(); addOpen = true">
            <Plus class="size-4" aria-hidden="true" />
            Add
          </Button>
          <DialogContent>
            <DialogHeader>
              <DialogTitle>{{ editingId ? 'Edit destination' : 'Add a destination' }}</DialogTitle>
              <DialogDescription>
                A domain, an IP address, or a CIDR range this VM should be able to reach.
                <template v-if="editingId">
                  Saving rewrites the entry and restarts any TTL on it.
                </template>
              </DialogDescription>
            </DialogHeader>

            <form class="space-y-4" :aria-busy="adding" @submit.prevent="saveTarget">
              <div class="space-y-2">
                <Label for="t-kind">Type</Label>
                <Select v-model="form.kind" @update:model-value="onKindChange">
                  <SelectTrigger id="t-kind" class="w-full">
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    <SelectItem value="domain">Domain</SelectItem>
                    <SelectItem value="host">Domain on a custom port</SelectItem>
                    <SelectItem value="ip">IP address or CIDR</SelectItem>
                  </SelectContent>
                </Select>
                <p id="t-kind-hint" role="status" aria-live="polite" class="text-xs text-muted-foreground">
                  {{ matchSummary }}
                </p>
              </div>

              <div class="space-y-2">
                <Label for="t-dest">Destination</Label>
                <Input
                  id="t-dest"
                  v-model="form.destination"
                  required
                  :placeholder="destinationPlaceholder"
                />
              </div>

              <div v-if="form.kind === 'domain'" class="space-y-2">
                <Label for="t-domain-ports">Allow on</Label>
                <Select v-model="form.domainPorts">
                  <SelectTrigger id="t-domain-ports" class="w-full">
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    <SelectItem v-for="c in domainPortChoices" :key="c.value" :value="c.value">
                      {{ c.label }}
                    </SelectItem>
                  </SelectContent>
                </Select>
                <p v-if="form.domainPorts === 'none'" class="text-xs text-muted-foreground">
                  The guest will be able to resolve this name and reach nothing at it. To allow ssh
                  or another protocol, add it as a domain on a custom port.
                </p>
              </div>

              <template v-if="form.kind === 'ip' || form.kind === 'host'">
                <div class="space-y-2">
                  <Label for="t-preset">Protocol</Label>
                  <Select v-model="form.preset" @update:model-value="onPresetChange">
                    <SelectTrigger id="t-preset" class="w-full">
                      <SelectValue />
                    </SelectTrigger>
                    <SelectContent>
                      <SelectItem v-for="p in portPresets" :key="p.key" :value="p.key">
                        {{ p.label }}
                      </SelectItem>
                    </SelectContent>
                  </Select>
                  <p v-if="presetWarning" class="text-xs text-muted-foreground">{{ presetWarning }}</p>
                </div>
                <div class="grid gap-4 sm:grid-cols-2">
                  <div class="space-y-2">
                    <Label for="t-transport">Transport</Label>
                    <Select v-model="form.transport">
                      <SelectTrigger id="t-transport" class="w-full">
                        <SelectValue />
                      </SelectTrigger>
                      <SelectContent>
                        <SelectItem value="tcp">tcp</SelectItem>
                        <SelectItem value="udp">udp</SelectItem>
                        <SelectItem v-if="form.kind === 'ip'" value="icmp">icmp (ping)</SelectItem>
                        <SelectItem value="any">any</SelectItem>
                      </SelectContent>
                    </Select>
                    <p v-if="form.transport === 'any'" class="text-xs text-muted-foreground">
                      Allows tcp and udp.<template v-if="form.kind === 'ip'"> To allow only ping, choose icmp.</template>
                    </p>
                  </div>
                  <div v-if="form.transport !== 'icmp'" class="space-y-2">
                    <Label for="t-ports">Ports</Label>
                    <Input id="t-ports" v-model="form.ports" placeholder="443, 80,443, 1000:2000" aria-describedby="t-ports-hint" />
                    <p id="t-ports-hint" class="text-xs text-muted-foreground">Empty means any port.</p>
                  </div>
                </div>
              </template>
              <div class="space-y-2">
                <Label for="t-note">Note</Label>
                <Input id="t-note" v-model="form.note" placeholder="why this is needed" />
              </div>
              <div class="space-y-2">
                <Label for="t-ttl">TTL (seconds)</Label>
                <Input
                  id="t-ttl"
                  v-model="form.ttl_seconds"
                  type="number"
                  min="0"
                  step="1"
                  inputmode="numeric"
                  aria-describedby="t-ttl-hint"
                />
                <p id="t-ttl-hint" class="text-xs text-muted-foreground">
                  0 keeps this until you remove it. Anything else is a time to live in seconds: the
                  allowance is removed for you when it runs out, and the host's policy is rewritten
                  without it.
                </p>
              </div>

              <FormError id="add-target-error" :message="addError" />

              <DialogFooter>
                <DialogClose as-child>
                  <Button type="button" variant="outline" class="font-mono text-xs">Cancel</Button>
                </DialogClose>
                <Button type="submit" class="font-mono text-xs" :disabled="adding">
                  <template v-if="editingId">{{ adding ? 'Saving…' : 'Save' }}</template>
                  <template v-else>{{ adding ? 'Adding…' : 'Add' }}</template>
                </Button>
              </DialogFooter>
            </form>
          </DialogContent>
        </Dialog>
      </div>

      <Alert v-if="allowAll" variant="destructive" class="mx-4 mb-4 w-auto">
        <AlertTitle>Everything is allowed right now</AlertTitle>
        <AlertDescription>
          This VM can reach any address and resolve any name for another
          {{ timeLeft(allowAll.expires_at) || 'unknown amount of time' }}. The rest of this list is
          not being enforced. Remove the {{ everywhere }} row to close it now.
        </AlertDescription>
      </Alert>

      <FormError v-if="loadError" id="targets-load-error" :message="loadError" class="mx-4 mb-3" />
      <FormError v-if="targetActionError" id="target-action-error" :message="targetActionError" class="mx-4 mb-3" />
      <DataTable label="Allowed destinations" sticky-actions class="hidden @3xl:block" :columns="targetColumns" :empty="!targets.length && !vmGroups.length" :frame="false">
        <template #empty>
          No destinations recorded.
        </template>
        <TableRow v-for="g in vmGroups" :key="g.id">
          <TableCell class="font-mono break-all">
            <span class="inline-flex items-center gap-1.5 font-semibold">
              <Layers class="size-3.5 shrink-0 text-muted-foreground" aria-hidden="true" />
              {{ g.name }}
            </span>
            <span class="mt-1 block text-xs text-muted-foreground">
              {{ g.entries.map(e => e.destination).join(', ') || 'empty group' }}
            </span>
            <HostList :hosts="groupHosts(g)" :hidden="hiddenGroupHostCount(g)" :row-id="g.id" />
          </TableCell>
          <TableCell class="text-xs whitespace-nowrap text-muted-foreground">
            <template v-if="!activityAvailable">—</template>
            <template v-else>{{ lastConnected(g) }}</template>
          </TableCell>
          <TableCell class="font-mono text-xs">
            <span v-if="!g.expires_at" class="text-muted-foreground">—</span>
            <span v-else :class="timeLeft(g.expires_at) === 'overdue' ? 'text-destructive' : 'text-muted-foreground'">
              {{ timeLeft(g.expires_at) }}
            </span>
          </TableCell>
          <TableCell class="font-mono text-muted-foreground">—</TableCell>
          <TableCell class="font-mono text-xs text-muted-foreground">
            group · {{ g.entries.length }} {{ g.entries.length === 1 ? 'entry' : 'entries' }}
          </TableCell>
          <TableCell class="font-mono text-muted-foreground">—</TableCell>
          <TableCell class="text-muted-foreground">{{ g.description || '—' }}</TableCell>
          <TableCell class="text-right">
            <GroupActions :g="g" />
          </TableCell>
        </TableRow>
        <TableRow v-for="t in targets" :key="t.id">
          <TableCell class="font-mono break-all">
            <Hostname :name="t.destination" />
            <HostList :hosts="visibleHosts(t)" :hidden="hiddenHostCount(t)" :row-id="t.id" />
          </TableCell>
          <TableCell class="text-xs whitespace-nowrap text-muted-foreground">
            <template v-if="!activityAvailable">—</template>
            <template v-else>{{ lastConnected(t) }}</template>
          </TableCell>
          <TableCell class="font-mono text-xs">
            <span v-if="!t.expires_at" class="text-muted-foreground">—</span>
            <span v-else :class="timeLeft(t.expires_at) === 'overdue' ? 'text-destructive' : 'text-muted-foreground'">
              {{ timeLeft(t.expires_at) }}
            </span>
          </TableCell>
          <TableCell class="font-mono text-muted-foreground">{{ portsLabel(t) }}</TableCell>
          <TableCell class="font-mono text-xs text-muted-foreground">
            {{ matchedOn(t) }}
          </TableCell>
          <TableCell class="font-mono text-muted-foreground">{{ t.transport || '—' }}</TableCell>
          <TableCell class="text-muted-foreground">{{ t.note || '—' }}</TableCell>
          <TableCell class="text-right">
            <TargetActions :t="t" />
          </TableCell>
        </TableRow>
      </DataTable>

      <ul class="divide-y divide-border border-t border-border @3xl:hidden" aria-label="Allowed destinations">
        <li v-if="!targets.length && !vmGroups.length" class="px-3 py-6 @md:px-4 text-center text-sm text-muted-foreground">
          No destinations recorded.
        </li>
        <li v-for="g in vmGroups" :key="g.id" class="px-3 py-3 @md:px-4">
          <div class="flex items-start justify-between gap-2">
            <div class="min-w-0 pt-1.5">
              <span class="inline-flex items-center gap-1.5 font-mono text-sm font-semibold [overflow-wrap:anywhere]">
                <Layers class="size-3.5 shrink-0 text-muted-foreground" aria-hidden="true" />
                {{ g.name }}
              </span>
              <p class="mt-1 font-mono text-xs [overflow-wrap:anywhere] text-muted-foreground">
                {{ g.entries.map(e => e.destination).join(', ') || 'empty group' }}
              </p>
            </div>
            <GroupActions :g="g" />
          </div>
          <p class="mt-1.5 font-mono text-[11px] text-muted-foreground">
            {{ groupMeta(g) }}<template v-if="g.expires_at"> · </template>
            <span v-if="g.expires_at" :class="timeLeft(g.expires_at) === 'overdue' && 'text-destructive'">
              {{ timeLeft(g.expires_at) === 'overdue' ? 'overdue' : `expires in ${timeLeft(g.expires_at)}` }}
            </span>
          </p>
          <p v-if="g.description" class="mt-1 text-xs text-muted-foreground">{{ g.description }}</p>
          <HostList :hosts="groupHosts(g)" :hidden="hiddenGroupHostCount(g)" :row-id="g.id" />
        </li>
        <li v-for="t in targets" :key="t.id" class="px-3 py-3 @md:px-4">
          <div class="flex items-start justify-between gap-2">
            <Hostname :name="t.destination" class="block min-w-0 pt-1.5 font-mono text-sm [overflow-wrap:anywhere]" />
            <TargetActions :t="t" />
          </div>
          <p class="mt-0.5 font-mono text-[11px] text-muted-foreground">
            {{ targetMeta(t) }}<template v-if="t.expires_at"> · </template>
            <span v-if="t.expires_at" :class="timeLeft(t.expires_at) === 'overdue' && 'text-destructive'">
              {{ timeLeft(t.expires_at) === 'overdue' ? 'overdue' : `expires in ${timeLeft(t.expires_at)}` }}
            </span>
          </p>
          <p v-if="t.note" class="mt-1 text-xs text-muted-foreground">{{ t.note }}</p>
          <HostList :hosts="visibleHosts(t)" :hidden="hiddenHostCount(t)" :row-id="t.id" />
        </li>
      </ul>
    </section>

    <section aria-labelledby="denied-heading" class="rounded-lg border border-border">
      <div class="flex flex-wrap items-center justify-between gap-3 p-3 @md:p-4">
        <h2 id="denied-heading" class="text-sm font-semibold">Denied destinations</h2>
        <div class="flex items-center gap-2">
          <Select v-model="deniedSeconds" @update:model-value="refreshDenied">
            <SelectTrigger id="denied-window" size="sm" class="w-36 font-mono text-xs @3xl:w-40" aria-label="Time window">
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              <SelectItem v-for="w in deniedWindows" :key="w.value" :value="w.value" class="font-mono text-xs">
                {{ w.label }}
              </SelectItem>
            </SelectContent>
          </Select>
          <Button
            variant="outline"
            size="sm"
            class="w-8 font-mono text-xs has-[>svg]:px-0 @md:w-auto @md:has-[>svg]:px-2.5"
            :disabled="deniedRefreshing"
            aria-label="Refresh allowed and denied destinations"
            @click="refreshAll"
          >
            <RefreshCw :class="['size-4', deniedRefreshing && 'animate-spin']" aria-hidden="true" />
            <span class="sr-only @md:not-sr-only">Refresh</span>
          </Button>
        </div>
      </div>

      <p v-if="!deniedFirstLoad && !deniedAvailable" class="px-4 pb-4 text-xs text-muted-foreground">
        Neither record could be read, so nothing is being reported here. This says nothing about
        whether this VM has been blocked.
      </p>

      <div v-else-if="deniedLoading && deniedFirstLoad" class="space-y-2 px-4 pb-4" aria-busy="true">
        <p class="sr-only">Loading denied attempts…</p>
        <Skeleton v-for="n in 3" :key="n" class="h-8 w-full" aria-hidden="true" />
      </div>

      <template v-else>
        <p v-if="!deniedRecording.lookups" class="px-4 pb-3 text-xs text-muted-foreground">
          Refused lookups are not being recorded, so names this VM could not resolve are missing
          from this list. Everything the ruleset dropped is still shown.
        </p>
        <p v-if="!deniedRecording.packets" class="px-4 pb-3 text-xs text-muted-foreground">
          Dropped connections are not being recorded, so only names the resolver refused are shown.
        </p>

        <FormError v-if="allowDeniedError" id="allow-denied-error" :message="allowDeniedError" class="mx-4 mb-3" />
        <DataTable label="Denied destinations" class="hidden @3xl:block" :columns="deniedColumns" :empty="!denied.length" :frame="false">
          <template #empty>
            Nothing has been denied.
          </template>
          <TableRow
            v-for="d in deniedSorted"
            :key="deniedKey(d)"
            :class="alreadyAllowed.has(d) && 'bg-primary/10 hover:bg-primary/15'"
          >
            <TableCell class="font-mono break-all">
              <Hostname :name="deniedDestination(d)" />
              <span v-if="d.domain && d.address" class="block text-xs text-muted-foreground">
                {{ d.address }}
              </span>
            </TableCell>
            <TableCell class="text-right font-mono tabular-nums">{{ d.attempts }}</TableCell>
            <TableCell class="text-right text-xs whitespace-nowrap text-muted-foreground">
              {{ alreadyAllowed.has(d) ? '' : timeAgo(d.last_seen) }}
            </TableCell>
            <TableCell class="text-right whitespace-nowrap">
              <span v-if="alreadyAllowed.has(d)" class="font-mono text-xs text-primary-text">
                <template v-if="alreadyAllowed.get(d)">
                  allowed via <span class="font-semibold">{{ alreadyAllowed.get(d) }}</span>
                </template>
                <template v-else>allowed</template>
              </span>
              <Button
                v-else
                variant="outline"
                size="sm"
                class="font-mono text-xs"
                :disabled="allowingDenied === deniedKey(d)"
                :aria-label="`Temporarily allow ${deniedDestination(d)} for 10 minutes`"
                @click="allowDenied(d)"
              >
                <ClockPlus :class="['size-3.5', allowingDenied === deniedKey(d) && 'animate-pulse']" aria-hidden="true" />
                {{ allowingDenied === deniedKey(d) ? 'Allowing…' : 'Temporarily allow' }}
              </Button>
            </TableCell>
          </TableRow>
        </DataTable>

        <ul class="divide-y divide-border border-t border-border @3xl:hidden" aria-label="Denied destinations" aria-live="polite">
          <li v-if="!denied.length" class="px-3 py-6 @md:px-4 text-center text-sm text-muted-foreground">
            Nothing has been denied.
          </li>
          <li
            v-for="d in deniedSorted"
            :key="deniedKey(d)"
            class="flex items-start justify-between gap-2 px-3 py-3 @md:px-4"
            :class="alreadyAllowed.has(d) && 'bg-primary/10'"
          >
            <div class="min-w-0 pt-1">
              <Hostname :name="deniedDestination(d)" class="block font-mono text-sm [overflow-wrap:anywhere]" />
              <p class="mt-0.5 font-mono text-[11px] [overflow-wrap:anywhere] text-muted-foreground">
                <span v-if="d.domain && d.address">{{ d.address }} · </span>
                <span class="tabular-nums">{{ d.attempts }} {{ d.attempts === 1 ? 'attempt' : 'attempts' }}</span>
                <template v-if="alreadyAllowed.has(d)">
                  · <span class="text-primary-text">allowed<template v-if="alreadyAllowed.get(d)"> via <span class="font-semibold">{{ alreadyAllowed.get(d) }}</span></template></span>
                </template>
                <template v-else> · {{ timeAgo(d.last_seen) }}</template>
              </p>
            </div>
            <Tooltip v-if="!alreadyAllowed.has(d)">
              <TooltipTrigger as-child>
                <Button
                  variant="outline"
                  size="icon-sm"
                  class="shrink-0"
                  :disabled="allowingDenied === deniedKey(d)"
                  :aria-label="`Temporarily allow ${deniedDestination(d)} for 10 minutes`"
                  @click="allowDenied(d)"
                >
                  <ClockPlus :class="['size-4', allowingDenied === deniedKey(d) && 'animate-pulse']" aria-hidden="true" />
                </Button>
              </TooltipTrigger>
              <TooltipContent>Allow for 10 minutes</TooltipContent>
            </Tooltip>
          </li>
        </ul>
      </template>
    </section>
  </TooltipProvider>
  </div>
</template>
