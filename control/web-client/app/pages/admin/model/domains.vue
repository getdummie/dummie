<script setup lang="ts">
import { Copy, Plus, ShieldCheck, Trash2 } from '@lucide/vue'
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
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { Switch } from '@/components/ui/switch'
import { TableCell, TableRow } from '@/components/ui/table'
import { Textarea } from '@/components/ui/textarea'
import type { DataTableColumn } from '@/lib/table'

const columns: DataTableColumn[] = [
  { key: 'tld', label: 'TLD' },
  { key: 'tls', label: 'TLS' },
  { key: 'edge', label: 'Edge' },
  { key: 'actions', label: 'Actions', align: 'right' },
]

definePageMeta({ middleware: ['auth', 'admin'] })
useHead({ title: 'admin · domains' })

interface DomainRow {
  id: string
  tld: string
  tls_enabled: boolean
  has_cert: boolean
  cert_not_after?: string
  cert_error?: string
  edge_client_id: string
}

interface DnsRecord {
  name: string
  value: string
}

interface S3Source {
  bucket: string
  region: string
  endpoint: string
  cert_object: string
  key_object: string
  auth: string
  role_arn: string
  credential_set: boolean
}

interface CertificateState {
  domain_id: string
  tld: string
  tls_enabled: boolean
  cert_mode: string
  acme_directory: string
  acme_email: string
  credential_set: boolean
  s3: S3Source
  names: string[]
  fingerprint: string
  not_after?: string
  issued_at?: string
  expires_in_days?: number
  error?: string
  in_flight: boolean
  stage?: string
  pending?: DnsRecord[]
}

const { authFetch } = useAuth()

const items = ref<DomainRow[]>([])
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

async function load() {
  loading.value = true
  error.value = null
  try {
    const res = await authFetch('/admin/domains')
    if (!res.ok) throw new Error(`HTTP ${res.status}`)
    const data = await res.json()
    items.value = data.items ?? []
  }
  catch (e) {
    error.value = e instanceof Error ? e.message : 'Failed to load domains'
  }
  finally {
    loading.value = false
  }
}
onMounted(load)

const edges = ref<{ id: string, name: string }[]>([])
const edgeError = ref<string | null>(null)

async function loadEdges() {
  try {
    const res = await authFetch('/admin/clients?limit=100')
    if (!res.ok) return
    const rows: { id: string, hostname: string, role: string, status: string }[] = (await res.json()).items ?? []
    edges.value = rows
      .filter(c => c.role === 'edge' && c.status !== 'revoked')
      .map(c => ({ id: c.id, name: c.hostname || c.id }))
  }
  catch {
  }
}
onMounted(loadEdges)

async function setEdge(d: DomainRow, edgeID: string) {
  edgeError.value = null
  try {
    const res = await authFetch(`/admin/domains/${d.id}/edge`, {
      method: 'PUT',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ edge_client_id: edgeID }),
    })
    if (!res.ok) throw new Error((await readMessage(res)) || `HTTP ${res.status}`)
    d.edge_client_id = edgeID
  }
  catch (e) {
    edgeError.value = e instanceof Error ? e.message : 'Could not set the edge'
  }
}

const createOpen = ref(false)
const creating = ref(false)
const createError = ref<string | null>(null)
const tld = ref('')

function resetForm() {
  tld.value = ''
  createError.value = null
}

async function create() {
  creating.value = true
  createError.value = null
  try {
    const res = await authFetch('/admin/domains', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ tld: tld.value }),
    })
    if (!res.ok) throw new Error((await readMessage(res)) || `HTTP ${res.status}`)
    createOpen.value = false
    resetForm()
    await load()
  }
  catch (e) {
    createError.value = e instanceof Error ? e.message : 'Could not create domain'
  }
  finally {
    creating.value = false
  }
}

const toDelete = ref<DomainRow | null>(null)
const deleting = ref(false)
const actionError = ref<string | null>(null)

async function confirmDelete() {
  if (!toDelete.value) return
  deleting.value = true
  actionError.value = null
  try {
    const res = await authFetch(`/admin/domains/${toDelete.value.id}`, { method: 'DELETE' })
    if (!res.ok) throw new Error((await readMessage(res)) || `HTTP ${res.status}`)
    toDelete.value = null
    await load()
  }
  catch (e) {
    actionError.value = e instanceof Error ? e.message : 'Could not delete domain'
  }
  finally {
    deleting.value = false
  }
}

const cert = ref<CertificateState | null>(null)
const credential = ref('')
const certOpen = ref(false)
const certBusy = ref(false)
const certError = ref<string | null>(null)

const certPem = ref('')
const keyPem = ref('')

const s3AccessKeyId = ref('')
const s3Secret = ref('')
const s3SessionToken = ref('')

function clearSecrets() {
  credential.value = ''
  s3AccessKeyId.value = ''
  s3Secret.value = ''
  s3SessionToken.value = ''
}

let poll: ReturnType<typeof setInterval> | null = null

function stopPolling() {
  if (poll) {
    clearInterval(poll)
    poll = null
  }
}
onBeforeUnmount(stopPolling)

function startPolling(id: string) {
  stopPolling()
  poll = setInterval(async () => {
    const state = await fetchCert(id)
    if (state && !state.in_flight) {
      stopPolling()
      await load()
    }
  }, 2000)
}

async function fetchCert(id: string): Promise<CertificateState | null> {
  try {
    const res = await authFetch(`/admin/domains/${id}/certificate`)
    if (!res.ok) throw new Error((await readMessage(res)) || `HTTP ${res.status}`)
    cert.value = await res.json()
    return cert.value
  }
  catch (e) {
    certError.value = e instanceof Error ? e.message : 'Could not load the certificate'
    return null
  }
}

async function openCert(d: DomainRow) {
  certError.value = null
  clearSecrets()
  certPem.value = ''
  keyPem.value = ''
  cert.value = null
  certOpen.value = true
  const state = await fetchCert(d.id)
  if (state?.in_flight) startPolling(d.id)
}

function closeCert(open: boolean) {
  certOpen.value = open
  if (!open) {
    stopPolling()
    clearSecrets()
    certPem.value = ''
    keyPem.value = ''
    cert.value = null
  }
}

async function certAction(path: string, init: RequestInit, onDone?: () => void) {
  if (!cert.value) return
  const id = cert.value.domain_id
  certBusy.value = true
  certError.value = null
  try {
    const res = await authFetch(`/admin/domains/${id}${path}`, init)
    if (!res.ok) throw new Error((await readMessage(res)) || `HTTP ${res.status}`)
    await fetchCert(id)
    await load()
    onDone?.()
  }
  catch (e) {
    certError.value = e instanceof Error ? e.message : 'The request failed'
  }
  finally {
    certBusy.value = false
  }
}

function saveSettings() {
  if (!cert.value) return
  return certAction('/tls', {
    method: 'PUT',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({
      enabled: cert.value.tls_enabled,
      cert_mode: cert.value.cert_mode,
      acme_directory: cert.value.acme_directory,
      acme_email: cert.value.acme_email,
      acme_credentials: credential.value,
      s3: {
        ...cert.value.s3,
        access_key_id: s3AccessKeyId.value,
        secret_access_key: s3Secret.value,
        session_token: s3SessionToken.value,
      },
    }),
  }, clearSecrets)
}

function upload() {
  return certAction('/certificate', {
    method: 'PUT',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ cert_pem: certPem.value, key_pem: keyPem.value }),
  }, () => { certPem.value = ''; keyPem.value = '' })
}

async function issue() {
  const id = cert.value?.domain_id
  await certAction('/certificate/issue', { method: 'POST' })
  if (id && cert.value?.in_flight) startPolling(id)
}

const continueOrder = () => certAction('/certificate/continue', { method: 'POST' })
const cancelOrder = () => certAction('/certificate/cancel', { method: 'POST' })
const removeCert = () => certAction('/certificate', { method: 'DELETE' })

async function copy(text: string) {
  try {
    await navigator.clipboard.writeText(text)
  }
  catch {
  }
}

function daysUntil(iso?: string): number | null {
  if (!iso) return null
  return Math.floor((new Date(iso).getTime() - Date.now()) / 86_400_000)
}

function tlsLabel(d: DomainRow): string {
  if (d.cert_error) return 'error'
  if (!d.has_cert) return 'no certificate'
  const days = daysUntil(d.cert_not_after)
  if (days === null) return d.tls_enabled ? 'on' : 'off'
  if (days < 0) return 'expired'
  if (!d.tls_enabled) return `off · ${days}d left`
  return `on · ${days}d left`
}

function tlsVariant(d: DomainRow): 'default' | 'secondary' | 'destructive' | 'outline' {
  const days = daysUntil(d.cert_not_after)
  if (d.cert_error || (days !== null && days < 0)) return 'destructive'
  if (!d.has_cert) return 'outline'
  if (days !== null && days < 30) return 'secondary'
  return d.tls_enabled ? 'default' : 'outline'
}

const isACME = computed(() => cert.value?.cert_mode === 'acme_manual' || cert.value?.cert_mode === 'acme_cloudflare')

const s3AuthOptions = [{ id: 'keys', name: 'keys — access key id and secret' }]

const pendingGroups = computed(() => {
  const byName = new Map<string, string[]>()
  for (const r of cert.value?.pending ?? []) {
    byName.set(r.name, [...(byName.get(r.name) ?? []), r.value])
  }
  return [...byName].map(([name, values]) => ({ name, values }))
})

const certModes = [
  { value: 'upload', label: 'upload — I supply the certificate' },
  { value: 'acme_manual', label: 'acme_manual — guided, I create the DNS records' },
  { value: 'acme_cloudflare', label: 'acme_cloudflare — automatic, renews unattended' },
  { value: 's3_pull', label: 's3_pull — pulled from a bucket daily' },
]

const acmeDirectories = [
  { value: 'staging', label: 'staging — untrusted, effectively no rate limit' },
  { value: 'production', label: 'production — real, 50 per domain per week' },
]
</script>

<template>
  <AdminShell>

    <div class="mt-8 flex items-end justify-between gap-4">
      <div>
        <p class="eyebrow mb-2 text-primary-text">// admin · domains</p>
        <h1 class="text-2xl font-semibold tracking-tight sm:text-3xl">Domains</h1>
        <p class="mt-2 max-w-2xl text-sm text-muted-foreground">
          DNS suffixes this installation owns. While exactly one exists, every client that enrolls is
          assigned it automatically. Each can be served over TLS with a wildcard certificate.
        </p>
      </div>
      <Dialog v-model:open="createOpen" @update:open="(v: boolean) => !v && resetForm()">
        <Button class="font-mono text-xs" @click="createOpen = true">
          <Plus class="size-4" aria-hidden="true" />
          New domain
        </Button>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>Add domain</DialogTitle>
            <DialogDescription>
              A suffix like <span class="font-mono">example.com</span> or <span class="font-mono">lab.internal</span>.
            </DialogDescription>
          </DialogHeader>
          <form class="space-y-4" :aria-busy="creating" @submit.prevent="create">
            <div class="space-y-2">
              <Label for="d-tld">TLD</Label>
              <Input id="d-tld" v-model="tld" placeholder="example.com" autocomplete="off" spellcheck="false" />
            </div>

            <FormError id="create-domain-error" :message="createError" />

            <DialogFooter>
              <DialogClose as-child>
                <Button type="button" variant="outline" class="font-mono text-xs">Cancel</Button>
              </DialogClose>
              <Button type="submit" class="font-mono text-xs" :disabled="creating || !tld.trim()">
                {{ creating ? 'Adding…' : 'Add' }}
              </Button>
            </DialogFooter>
          </form>
        </DialogContent>
      </Dialog>
    </div>

    <Alert v-if="error" variant="destructive" class="mt-6">
      <AlertTitle>Could not load domains</AlertTitle>
      <AlertDescription>{{ error }}</AlertDescription>
    </Alert>

    <Alert v-if="edgeError" variant="destructive" class="mt-6">
      <AlertTitle>Could not set the edge</AlertTitle>
      <AlertDescription>{{ edgeError }}</AlertDescription>
    </Alert>

    <DataTable
      label="Domains"
      :columns="columns"
      :loading="loading"
      :loading-rows="3"
      loading-label="Loading domains…"
      :empty="!items.length"
      class="mt-6"
    >
      <template #empty>
        No domains yet. Clients will enroll without one until you add exactly one.
      </template>
      <TableRow v-for="d in items" :key="d.id">
        <TableCell class="font-mono">{{ d.tld }}</TableCell>
        <TableCell>
          <Badge :variant="tlsVariant(d)" class="font-mono text-xs">{{ tlsLabel(d) }}</Badge>
        </TableCell>
        <TableCell class="min-w-44">
          <OptionCombobox
            :id="`domain-edge-${d.id}`"
            :model-value="d.edge_client_id"
            :options="edges"
            default-label="none: hosts direct"
            search-placeholder="Search edges…"
            @update:model-value="v => setEdge(d, v)"
          />
        </TableCell>
        <TableCell class="space-x-1 text-right">
          <Button
            variant="ghost"
            size="icon"
            :aria-label="`Certificate for ${d.tld}`"
            @click="openCert(d)"
          >
            <ShieldCheck class="size-4" aria-hidden="true" />
          </Button>
          <Button
            variant="ghost"
            size="icon"
            class="text-destructive hover:text-destructive"
            :aria-label="`Delete domain ${d.tld}`"
            @click="toDelete = d"
          >
            <Trash2 class="size-4" aria-hidden="true" />
          </Button>
        </TableCell>
      </TableRow>
    </DataTable>

    <Dialog :open="certOpen" @update:open="closeCert">
      <DialogContent class="max-h-[85vh] overflow-y-auto sm:max-w-2xl">
        <DialogHeader>
          <DialogTitle>Certificate for {{ cert?.tld ?? '…' }}</DialogTitle>
          <DialogDescription>
            One wildcard certificate serves every guest on this domain, and every browser terminal.
          </DialogDescription>
        </DialogHeader>

        <div v-if="cert" class="space-y-6">
          <div class="rounded-md border border-border p-3">
            <p class="text-xs text-muted-foreground">
              Must cover, on one certificate:
            </p>
            <ul class="mt-2 space-y-1 font-mono text-xs">
              <li v-for="n in cert.names" :key="n">{{ n }}</li>
            </ul>
            <p class="mt-2 text-xs text-muted-foreground">
              A wildcard matches one label, so
              <span class="font-mono">*.{{ cert.tld }}</span> does not cover the consoles —
              both names are required, which is why only DNS-01 can prove this.
            </p>
          </div>

          <div v-if="cert.fingerprint" class="space-y-1 text-sm">
            <p>
              Issued {{ cert.issued_at?.slice(0, 10) }}, expires {{ cert.not_after?.slice(0, 10) }}
              <span v-if="cert.expires_in_days !== undefined" class="text-muted-foreground">
                ({{ cert.expires_in_days }} days)
              </span>
            </p>
            <p class="truncate font-mono text-xs text-muted-foreground">{{ cert.fingerprint }}</p>
          </div>
          <p v-else class="text-sm text-muted-foreground">No certificate yet.</p>

          <Alert v-if="cert.error" variant="destructive">
            <AlertTitle>The last attempt failed</AlertTitle>
            <AlertDescription>{{ cert.error }}</AlertDescription>
          </Alert>

          <div class="space-y-4 border-t border-border pt-4">
            <div class="space-y-2">
              <Label for="c-mode">How it is obtained</Label>
              <Select v-model="cert.cert_mode">
                <SelectTrigger id="c-mode" class="w-full">
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  <SelectItem v-for="m in certModes" :key="m.value" :value="m.value">
                    {{ m.label }}
                  </SelectItem>
                </SelectContent>
              </Select>
              <p class="text-xs text-muted-foreground">
                <span class="font-mono">acme_cloudflare</span> renews on its own and
                <span class="font-mono">s3_pull</span> picks up whatever is in the bucket each day. The
                other two need someone present, so they are warned about as they approach expiry instead.
              </p>
            </div>

            <template v-if="isACME">
              <div class="space-y-2">
                <Label for="c-dir">Directory</Label>
                <Select v-model="cert.acme_directory">
                  <SelectTrigger id="c-dir" class="w-full">
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    <SelectItem v-for="d in acmeDirectories" :key="d.value" :value="d.value">
                      {{ d.label }}
                    </SelectItem>
                  </SelectContent>
                </Select>
              </div>
              <div class="space-y-2">
                <Label for="c-email">Account email</Label>
                <Input id="c-email" v-model="cert.acme_email" type="email" placeholder="ops@example.com" autocomplete="off" />
              </div>
            </template>

            <div v-if="cert.cert_mode === 'acme_cloudflare'" class="space-y-2">
              <Label for="c-token">
                Cloudflare API token
                <span class="ml-1 font-normal text-muted-foreground">
                  · {{ cert.credential_set ? 'set' : 'not set' }}
                </span>
              </Label>
              <Input
                id="c-token"
                v-model="credential"
                type="password"
                autocomplete="new-password"
                :placeholder="cert.credential_set ? '••••••••' : 'Zone:DNS:Edit on this zone'"
              />
              <p class="text-xs text-muted-foreground">
                Stored on this server only and never shown again. Never sent to a qemu host —
                it can rewrite the zone, and the hosts have no use for it.
                Leave blank to keep the stored one.
              </p>
            </div>

            <template v-if="cert.cert_mode === 's3_pull'">
              <div class="grid gap-4 sm:grid-cols-2">
                <div class="space-y-2">
                  <Label for="c-s3-bucket">Bucket</Label>
                  <Input id="c-s3-bucket" v-model="cert.s3.bucket" placeholder="my-certs" autocomplete="off" spellcheck="false" />
                </div>
                <div class="space-y-2">
                  <Label for="c-s3-region">Region</Label>
                  <Input id="c-s3-region" v-model="cert.s3.region" placeholder="ap-south-1" autocomplete="off" spellcheck="false" />
                </div>
              </div>
              <div class="space-y-2">
                <Label for="c-s3-cert">Certificate chain object key</Label>
                <Input id="c-s3-cert" v-model="cert.s3.cert_object" class="font-mono text-xs" :placeholder="`live/${cert.tld}/fullchain.pem`" autocomplete="off" spellcheck="false" />
              </div>
              <div class="space-y-2">
                <Label for="c-s3-key">Private key object key</Label>
                <Input id="c-s3-key" v-model="cert.s3.key_object" class="font-mono text-xs" :placeholder="`live/${cert.tld}/privkey.pem`" autocomplete="off" spellcheck="false" />
              </div>
              <div class="space-y-2">
                <Label for="c-s3-endpoint">
                  Endpoint <span class="ml-1 font-normal text-muted-foreground">· optional</span>
                </Label>
                <Input id="c-s3-endpoint" v-model="cert.s3.endpoint" placeholder="https://s3.example.com" autocomplete="off" spellcheck="false" />
                <p class="text-xs text-muted-foreground">Only for S3-compatible stores. Leave blank for AWS.</p>
              </div>
              <div class="space-y-2">
                <Label for="c-s3-auth">Credentials</Label>
                <OptionCombobox
                  id="c-s3-auth"
                  :model-value="cert.s3.auth === 'keys' ? 'keys' : ''"
                  :options="s3AuthOptions"
                  default-label="iam — this server's role"
                  search-placeholder="Search…"
                  @update:model-value="v => { if (cert) cert.s3.auth = v || 'iam' }"
                />
              </div>
              <div v-if="cert.s3.auth === 'keys'" class="space-y-4">
                <p class="text-xs text-muted-foreground">
                  Keys · {{ cert.s3.credential_set ? 'set' : 'not set' }}. Stored on this server only and
                  never shown again. Leave blank to keep the stored ones.
                </p>
                <div class="grid gap-4 sm:grid-cols-2">
                  <div class="space-y-2">
                    <Label for="c-s3-akid">Access key id</Label>
                    <Input id="c-s3-akid" v-model="s3AccessKeyId" autocomplete="off" spellcheck="false" :placeholder="cert.s3.credential_set ? '••••••••' : 'AKIA…'" />
                  </div>
                  <div class="space-y-2">
                    <Label for="c-s3-secret">Secret access key</Label>
                    <Input id="c-s3-secret" v-model="s3Secret" type="password" autocomplete="new-password" :placeholder="cert.s3.credential_set ? '••••••••' : ''" />
                  </div>
                </div>
                <div class="space-y-2">
                  <Label for="c-s3-token">
                    Session token <span class="ml-1 font-normal text-muted-foreground">· optional</span>
                  </Label>
                  <Input id="c-s3-token" v-model="s3SessionToken" type="password" autocomplete="new-password" />
                  <p class="text-xs text-muted-foreground">
                    Session tokens expire, and the daily pull fails once this one does.
                  </p>
                </div>
              </div>
              <div class="space-y-2">
                <Label for="c-s3-role">
                  Role to assume <span class="ml-1 font-normal text-muted-foreground">· optional</span>
                </Label>
                <Input id="c-s3-role" v-model="cert.s3.role_arn" class="font-mono text-xs" placeholder="arn:aws:iam::123456789012:role/cert-reader" autocomplete="off" spellcheck="false" />
                <p class="text-xs text-muted-foreground">
                  Assumed with the credentials above, for example to read a bucket in another account.
                  Needs only <span class="font-mono">s3:GetObject</span> on the two keys.
                </p>
              </div>
            </template>

            <div class="flex items-start gap-3">
              <Switch
                id="c-enabled"
                :model-value="cert.tls_enabled"
                :disabled="!cert.fingerprint"
                @update:model-value="(v: boolean) => { if (cert) cert.tls_enabled = v }"
              />
              <div class="space-y-1">
                <Label for="c-enabled">Serve this domain over TLS</Label>
                <p class="text-xs text-muted-foreground">
                  Opens port 443 on every host on this domain and makes their session cookies
                  Secure. Needs a certificate first.
                </p>
              </div>
            </div>

            <Button class="font-mono text-xs" :disabled="certBusy" @click="saveSettings">
              {{ certBusy ? 'Saving…' : 'Save settings' }}
            </Button>
          </div>

          <div v-if="cert.cert_mode === 'upload'" class="space-y-3 border-t border-border pt-4">
            <div class="space-y-2">
              <Label for="c-cert">Certificate chain (PEM)</Label>
              <Textarea id="c-cert" v-model="certPem" rows="5" class="font-mono text-xs" placeholder="-----BEGIN CERTIFICATE-----" spellcheck="false" />
              <p class="text-xs text-muted-foreground">Leaf first, then any intermediates.</p>
            </div>
            <div class="space-y-2">
              <Label for="c-key">Private key (PEM)</Label>
              <Textarea id="c-key" v-model="keyPem" rows="5" class="font-mono text-xs" placeholder="-----BEGIN PRIVATE KEY-----" spellcheck="false" />
            </div>
            <Button class="font-mono text-xs" :disabled="certBusy || !certPem.trim() || !keyPem.trim()" @click="upload">
              {{ certBusy ? 'Installing…' : 'Install certificate' }}
            </Button>
          </div>

          <div v-else class="space-y-3 border-t border-border pt-4">
            <div v-if="cert.in_flight && pendingGroups.length" class="space-y-3">
              <p class="text-sm">
                Create {{ pendingGroups.length === 1 ? 'this TXT record' : 'these TXT records' }},
                wait for {{ pendingGroups.length === 1 ? 'it' : 'them' }} to propagate, then continue.
              </p>

              <div v-for="g in pendingGroups" :key="g.name" class="space-y-2 rounded-md border border-border p-3">
                <div class="flex items-center justify-between gap-2">
                  <div class="min-w-0">
                    <p class="eyebrow text-muted-foreground">Name</p>
                    <p class="truncate font-mono text-xs">{{ g.name }}</p>
                  </div>
                  <Button variant="ghost" size="icon" aria-label="Copy record name" @click="copy(g.name)">
                    <Copy class="size-3.5" aria-hidden="true" />
                  </Button>
                </div>

                <div>
                  <p class="eyebrow text-muted-foreground">
                    {{ g.values.length === 1 ? 'Value' : `${g.values.length} values — add all of them` }}
                  </p>
                  <div v-for="(v, i) in g.values" :key="i" class="flex items-center justify-between gap-2">
                    <span class="truncate font-mono text-xs text-muted-foreground">{{ v }}</span>
                    <Button variant="ghost" size="icon" aria-label="Copy record value" @click="copy(v)">
                      <Copy class="size-3.5" aria-hidden="true" />
                    </Button>
                  </div>
                </div>

                <p v-if="g.values.length > 1" class="text-xs text-muted-foreground">
                  Both values must exist at this name at the same time. Add the second as a new
                  record — do not replace the first.
                </p>
              </div>

              <p v-if="cert.stage && cert.stage !== 'waiting for the dns records to be created'"
                 class="text-sm text-muted-foreground">
                {{ cert.stage }}
              </p>

              <div class="flex gap-2">
                <Button class="font-mono text-xs" :disabled="certBusy" @click="continueOrder">
                  The records are live
                </Button>
                <Button variant="outline" class="font-mono text-xs" :disabled="certBusy" @click="cancelOrder">
                  Cancel order
                </Button>
              </div>

              <p class="text-xs text-muted-foreground">
                Check them yourself first:
                <span class="font-mono">dig +short TXT {{ pendingGroups[0]?.name }}</span>
              </p>
            </div>

            <div v-else-if="cert.in_flight" class="flex items-center gap-3">
              <p class="text-sm text-muted-foreground">{{ cert.stage || 'Order running…' }}</p>
              <Button
                v-if="cert.cert_mode === 'acme_manual'"
                variant="outline"
                class="font-mono text-xs"
                :disabled="certBusy"
                @click="cancelOrder"
              >
                Cancel
              </Button>
            </div>

            <Button v-else class="font-mono text-xs" :disabled="certBusy" @click="issue">
              <template v-if="cert.cert_mode === 's3_pull'">Pull now</template>
              <template v-else>{{ cert.fingerprint ? 'Renew now' : 'Request a certificate' }}</template>
            </Button>
          </div>

          <FormError id="cert-error" :message="certError" />

          <div v-if="cert.fingerprint" class="border-t border-border pt-4">
            <Button variant="destructive" class="font-mono text-xs" :disabled="certBusy" @click="removeCert">
              Remove certificate
            </Button>
            <p class="mt-2 text-xs text-muted-foreground">
              Takes every host on this domain back to plain HTTP.
            </p>
          </div>
        </div>

        <p v-else-if="!certError" class="py-6 text-sm text-muted-foreground">Loading…</p>
        <FormError v-else id="cert-load-error" :message="certError" />
      </DialogContent>
    </Dialog>

    <Dialog :open="!!toDelete" @update:open="(v: boolean) => { if (!v) toDelete = null }">
      <DialogContent>
        <DialogHeader>
          <DialogTitle>Delete domain</DialogTitle>
          <DialogDescription>
            Remove <span class="font-mono text-foreground">{{ toDelete?.tld }}</span>.
            Clients assigned to it are kept, but lose their domain. Its certificate is deleted too.
          </DialogDescription>
        </DialogHeader>
        <FormError id="delete-domain-error" :message="actionError" />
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
