
export const domainPortChoices = [
  { value: '80,443', label: 'https and http (443, 80)' },
  { value: '443', label: 'https only (443)' },
  { value: '80', label: 'http only (80)' },
  { value: 'none', label: 'lookup only — resolves, no access' },
]

export const portPresets = [
  { key: 'ssh', label: 'SSH / SFTP (tcp 22)', transport: 'tcp', ports: '22' },
  { key: 'https', label: 'HTTPS (tcp 443)', transport: 'tcp', ports: '443' },
  { key: 'http', label: 'HTTP (tcp 80)', transport: 'tcp', ports: '80' },
  { key: 'postgres', label: 'PostgreSQL (tcp 5432)', transport: 'tcp', ports: '5432' },
  { key: 'mysql', label: 'MySQL (tcp 3306)', transport: 'tcp', ports: '3306' },
  { key: 'redis', label: 'Redis (tcp 6379)', transport: 'tcp', ports: '6379' },
  { key: 'smtp', label: 'SMTP submission (tcp 587)', transport: 'tcp', ports: '587' },
  { key: 'smtps', label: 'SMTPS (tcp 465)', transport: 'tcp', ports: '465' },
  { key: 'ntp', label: 'NTP (udp 123)', transport: 'udp', ports: '123' },
  { key: 'ftp', label: 'FTP control (tcp 21)', transport: 'tcp', ports: '21' },
  { key: 'custom', label: 'Custom…', transport: '', ports: '' },
]

export interface TargetRecord {
  id: string
  destination: string
  kind: 'domain' | 'ip' | 'host'
  transport: '' | 'tcp' | 'udp' | 'icmp' | 'any'
  ports: string
  note: string
  created_at: string
  expires_at: string
}

export const everywhere = '0.0.0.0/0'

export function isEverywhere(t: TargetRecord) {
  return t.kind === 'ip' && t.destination === everywhere && t.transport === 'any' && !t.ports
}

export type GroupEntry = Pick<TargetRecord, 'kind' | 'destination' | 'transport' | 'ports' | 'note'>

export interface DestinationGroup {
  id: string
  name: string
  description: string
  entries: GroupEntry[]
  vm_count?: number
  created_at: string
  updated_at: string
}

export interface VmGroup {
  id: string
  group_id: string
  name: string
  description: string
  entries: GroupEntry[]
  created_at: string
  expires_at: string
}

// Flattens attached groups into plain records so coverage checks and tables
// can treat them like the VM's own destinations.
export function groupEntriesAsTargets(groups: VmGroup[]): TargetRecord[] {
  return groups.flatMap(g => g.entries.map((e, i) => ({
    ...e,
    id: `${g.id}-${i}`,
    note: `group ${g.name}${e.note ? `: ${e.note}` : ''}`,
    created_at: g.created_at,
    expires_at: g.expires_at,
  })))
}

export interface TargetActivity {
  target_id: string
  last_connected: string
  hosts: { host: string, last_seen: string }[]
}

export interface DeniedAttempt {
  kind: 'lookup' | 'packet'
  domain: string
  address: string
  proto: string
  port: number
  app_proto: string
  attempts: number
  last_seen: string
  signature: string
}

export interface TargetForm {
  kind: string
  destination: string
  transport: string
  ports: string
  domainPorts: string
  note: string
  preset: string
  ttl_seconds: string
}

export function blankTarget(): TargetForm {
  return {
    kind: 'domain',
    destination: '',
    transport: 'tcp',
    ports: '',
    domainPorts: '80,443',
    note: '',
    preset: 'custom',
    ttl_seconds: '0',
  }
}

export function resetForKind(form: TargetForm) {
  form.ports = ''
  form.domainPorts = '80,443'
  form.transport = 'tcp'
  form.preset = 'custom'
}

export function applyPreset(form: TargetForm, key: string) {
  const preset = portPresets.find(p => p.key === key)
  if (!preset || preset.key === 'custom') return
  form.transport = preset.transport
  form.ports = preset.ports
}

export function destinationPlaceholder(kind: string) {
  if (kind === 'host') return 'db.example.com'
  return kind === 'domain' ? 'ifconfig.io' : '1.1.1.1 or 10.0.0.0/8'
}

export function matchSummary(kind: string) {
  if (kind === 'host') {
    return 'The host looks the name up every 30 seconds and allows whatever addresses it returns, on the transport and ports below. When those addresses change, the rule changes with them. Only this exact name is allowed, not its subdomains.'
  }
  return kind === 'domain'
    ? 'Matched by name — the TLS SNI or the HTTP host — and answered by the resolver. Only 443 and 80 can be checked this way.'
    : 'Matched by address in the rule header, with the transport and ports below. This is how anything that is not https or http is allowed.'
}

export function presetWarning(preset: string) {
  return preset === 'ftp'
    ? 'FTP moves data on a second, unpredictable port. Add the passive port range your server is configured for as another entry, or use SFTP, which needs only port 22.'
    : ''
}

export function toTargetPayload(form: TargetForm) {
  return {
    kind: form.kind,
    destination: form.destination,
    transport: form.transport,
    ports: form.kind === 'domain' ? form.domainPorts : form.ports,
    note: form.note,
    ttl_seconds: Number(form.ttl_seconds),
  }
}

export function targetToForm(t: GroupEntry, ttlSeconds: number): TargetForm {
  const form = blankTarget()
  form.kind = t.kind
  form.destination = t.destination
  form.note = t.note
  form.ttl_seconds = String(ttlSeconds)
  if (t.kind === 'domain') {
    form.domainPorts = t.ports || '80,443'
    return form
  }
  form.transport = t.transport || 'tcp'
  form.ports = t.ports
  form.preset = portPresets.find(p => p.transport === form.transport && p.ports === form.ports)?.key ?? 'custom'
  return form
}

const multiPartSuffixes = new Set([
  'co.uk', 'org.uk', 'ac.uk', 'gov.uk', 'me.uk', 'co.in', 'ac.in', 'gov.in',
  'co.jp', 'ne.jp', 'or.jp', 'com.au', 'net.au', 'org.au', 'co.nz', 'com.br',
  'com.cn', 'com.mx', 'com.sg', 'com.tr', 'co.kr', 'co.il', 'co.za', 'com.ar',
])

// Splits a hostname into everything left of the registrable domain and the
// registrable domain itself, so the latter can be emphasised.
export function splitHostname(name: string) {
  const trimmed = name.trim().replace(/\.$/, '')
  const plain = { prefix: '', root: trimmed }
  if (!trimmed.includes('.') || trimmed.includes(':') || /^[\d.]+(\/\d+)?$/.test(trimmed)) return plain

  const labels = trimmed.split('.')
  const take = labels.length > 2 && multiPartSuffixes.has(labels.slice(-2).join('.')) ? 3 : 2
  if (labels.length <= take) return plain
  return { prefix: `${labels.slice(0, -take).join('.')}.`, root: labels.slice(-take).join('.') }
}

function normalizeName(s: string) {
  return s.trim().toLowerCase().replace(/\.$/, '')
}

function portsCover(spec: string, port: number) {
  if (spec === '') return true
  if (spec === 'none') return false
  return spec.split(',').some((part) => {
    const [lo, hi] = part.split(':')
    const from = Number(lo)
    const to = hi === undefined ? from : Number(hi)
    if (!Number.isFinite(from) || !Number.isFinite(to)) return false
    return port >= from && port <= to
  })
}

function ipToInt(ip: string) {
  const parts = ip.split('.')
  if (parts.length !== 4) return null
  let n = 0
  for (const p of parts) {
    const v = Number(p)
    if (!Number.isInteger(v) || v < 0 || v > 255) return null
    n = n * 256 + v
  }
  return n
}

function addressCovered(destination: string, address: string) {
  if (destination === address) return true
  const slash = destination.indexOf('/')
  if (slash < 0) return false
  const bits = Number(destination.slice(slash + 1))
  const base = ipToInt(destination.slice(0, slash))
  const addr = ipToInt(address)
  if (base === null || addr === null || !Number.isInteger(bits) || bits < 0 || bits > 32) return false
  if (bits === 0) return true
  const mask = (0xFFFFFFFF << (32 - bits)) >>> 0
  return ((base & mask) >>> 0) === ((addr & mask) >>> 0)
}

function transportCovers(spec: string, proto: string) {
  const transport = spec || 'tcp'
  if (transport === proto) return true
  return transport === 'any' && (proto === 'tcp' || proto === 'udp')
}

function nameCovered(allowed: string, name: string) {
  return !!name && (name === allowed || name.endsWith(`.${allowed}`))
}

// The allowed parent domain that covers a denied name, when the name itself is
// not listed; used to explain why a subdomain shows as allowed.
export function deniedParent(d: DeniedAttempt, targets: TargetRecord[]) {
  const name = normalizeName(d.domain)
  if (!name) return null
  const names = targets.filter(t => t.kind === 'domain').map(t => normalizeName(t.destination))
  if (names.includes(name)) return null
  return names.find(n => name.endsWith(`.${n}`)) ?? null
}

// A denied attempt matched against the current allowlist: a name resolves if it
// is listed at all, everything else has to match address, transport and port.
export function deniedCovered(d: DeniedAttempt, targets: TargetRecord[]) {
  if (targets.some(isEverywhere)) return true
  const name = normalizeName(d.domain)
  if (d.kind === 'lookup') {
    return targets.some(t => (t.kind === 'domain' && nameCovered(normalizeName(t.destination), name))
      || (t.kind === 'host' && normalizeName(t.destination) === name))
  }
  const byName = name && targets.some(t => t.kind === 'domain'
    && nameCovered(normalizeName(t.destination), name)
    && portsCover(t.ports || '80,443', d.port))
  if (byName) return true
  const byHost = name && targets.some(t => t.kind === 'host'
    && normalizeName(t.destination) === name
    && transportCovers(t.transport, d.proto)
    && portsCover(t.ports, d.port))
  if (byHost) return true
  if (!d.address) return false
  return targets.some(t => t.kind === 'ip'
    && addressCovered(t.destination, d.address)
    && transportCovers(t.transport, d.proto)
    && (d.proto === 'icmp' || portsCover(t.ports, d.port)))
}

export const tempAllowTTL = 600

export function deniedKey(d: DeniedAttempt) {
  return `${d.kind}-${d.domain}-${d.address}-${d.proto}-${d.port}`
}

export function tempAllowPayload(d: DeniedAttempt, ttl = tempAllowTTL) {
  const byName = d.kind === 'lookup' || (!!d.domain && (d.port === 443 || d.port === 80))
  const rule = byName
    ? {
        kind: 'domain',
        destination: d.domain,
        transport: 'tcp',
        ports: d.kind === 'lookup' ? '80,443' : String(d.port),
      }
    : {
        kind: 'ip',
        destination: d.address,
        transport: d.proto === 'icmp' ? 'icmp' : (d.proto || 'tcp'),
        ports: d.proto === 'icmp' ? '' : String(d.port),
      }
  return { ...rule, note: '', ttl_seconds: ttl }
}

export function describeTarget(form: TargetForm) {
  if (form.kind === 'domain') {
    const choice = domainPortChoices.find(c => c.value === form.domainPorts)
    return choice?.label ?? form.domainPorts
  }
  if (form.transport === 'icmp') return 'ping'
  return `${form.transport} ${form.ports || 'any port'}`
}
