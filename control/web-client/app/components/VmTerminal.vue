<script setup lang="ts">
import { FitAddon } from '@xterm/addon-fit'
import { WebLinksAddon } from '@xterm/addon-web-links'
import { Terminal } from '@xterm/xterm'
import '@xterm/xterm/css/xterm.css'
import { toast } from 'vue-sonner'

// dark defaults to undefined, not false: left unset the terminal follows the
// app theme, while the console page passes its own.
const props = withDefaults(defineProps<{
  vmId: string
  fontSize?: number
  dark?: boolean
  // Directory the shell changes into each time it connects.
  cwd?: string
}>(), { dark: undefined, cwd: undefined })

export type Phase = 'loading' | 'connecting' | 'open' | 'closed' | 'error'

interface VM {
  name: string
  vm_id: string
  status: string
  console_url: string
}

interface ConsoleToken {
  url: string
  token: string
  expires_in: number
}

const emit = defineEmits<{
  phase: [phase: Phase]
  message: [message: string | null]
  vm: [vm: VM]
}>()

const { authFetch } = useAuth()
const colorMode = useColorMode()

const themes = {
  dark: {
    background: '#09090b',
    foreground: '#e4e4e7',
    cursor: '#e4e4e7',
    selectionBackground: '#3f3f46',
  },
  light: {
    background: '#ffffff',
    foreground: '#18181b',
    cursor: '#18181b',
    cursorAccent: '#ffffff',
    selectionBackground: '#bfdbfe',
    black: '#18181b',
    red: '#b91c1c',
    green: '#15803d',
    yellow: '#a16207',
    blue: '#1d4ed8',
    magenta: '#a21caf',
    cyan: '#0e7490',
    white: '#71717a',
    brightBlack: '#52525b',
    brightRed: '#dc2626',
    brightGreen: '#16a34a',
    brightYellow: '#ca8a04',
    brightBlue: '#2563eb',
    brightMagenta: '#c026d3',
    brightCyan: '#0891b2',
    brightWhite: '#27272a',
  },
} as const

const isDark = computed(() => props.dark ?? colorMode.value === 'dark')
const theme = computed(() => isDark.value ? themes.dark : themes.light)

const phase = ref<Phase>('loading')
const message = ref<string | null>(null)

watch(phase, p => emit('phase', p))
watch(message, m => emit('message', m))

const termEl = useTemplateRef<HTMLDivElement>('termEl')
let term: Terminal | null = null
let fit: FitAddon | null = null
let ws: WebSocket | null = null
let resizeObserver: ResizeObserver | null = null

watch(theme, (t) => {
  if (term) term.options.theme = { ...t }
})

const encoder = new TextEncoder()

async function readMessage(res: Response): Promise<string | null> {
  try {
    const b = await res.json()
    return typeof b?.message === 'string' ? b.message : null
  }
  catch {
    return null
  }
}

let sentCols = 0
let sentRows = 0

// A pty resize makes full-screen apps redraw, so only send one when the grid
// really changed — a few stray pixels from browser chrome must not count.
function sendResize() {
  if (!term || ws?.readyState !== WebSocket.OPEN) return
  if (term.cols === sentCols && term.rows === sentRows) return
  sentCols = term.cols
  sentRows = term.rows
  ws.send(JSON.stringify({ type: 'resize', cols: sentCols, rows: sentRows }))
}

function fitAndResize() {
  try {
    fit?.fit()
  }
  catch {
    return
  }
  sendResize()
}

async function connect() {
  if (!term) return
  phase.value = 'connecting'
  message.value = null

  let creds: ConsoleToken
  try {
    const res = await authFetch(`/vms/${props.vmId}/console-token`, { method: 'POST' })
    if (!res.ok) throw new Error((await readMessage(res)) || `HTTP ${res.status}`)
    creds = await res.json()
  }
  catch (e) {
    phase.value = 'error'
    message.value = e instanceof Error ? e.message : 'Could not get permission to open a console'
    return
  }

  const url = new URL(creds.url)
  url.searchParams.set('token', creds.token)

  const sock = new WebSocket(url.toString())
  sock.binaryType = 'arraybuffer'
  ws = sock

  sock.onopen = () => {
    phase.value = 'open'
    message.value = null
    sentCols = 0 // a fresh pty needs its size even if the grid did not change
    sentRows = 0
    fitAndResize()
    if (props.cwd) send(`cd -- '${props.cwd.replaceAll('\'', `'\\''`)}' && clear\r`)
    term?.focus()
  }
  sock.onmessage = (ev) => {
    if (typeof ev.data === 'string') return
    term?.write(new Uint8Array(ev.data as ArrayBuffer))
  }
  sock.onerror = () => {
    message.value = 'The connection failed. The VM may be stopped, or the console may not be reachable from here.'
  }
  sock.onclose = (ev) => {
    if (ws === sock) ws = null
    phase.value = 'closed'
    if (!message.value) {
      message.value = ev.reason || 'The session ended.'
    }
  }
}

function disconnect() {
  const sock = ws
  ws = null
  sock?.close(1000, 'closed by the user')
}

function send(data: string) {
  if (ws?.readyState === WebSocket.OPEN) ws.send(encoder.encode(data))
}

function focus() {
  term?.focus()
}

// Armed by the mobile modifier keys. Mapped over the data stream rather than
// over keydown, because virtual keyboards report keydown as 229/Unidentified.
const ctrlArmed = ref(false)
const shiftArmed = ref(false)

function applyModifiers(input: string): string {
  const ctrl = ctrlArmed.value
  const shift = shiftArmed.value
  if (!ctrl && !shift) return input
  ctrlArmed.value = false
  shiftArmed.value = false
  if (input.length !== 1) return input

  const data = shift ? input.toUpperCase() : input
  if (!ctrl) return data

  const c = data.toUpperCase().charCodeAt(0)
  if (c >= 0x40 && c <= 0x5F) return String.fromCharCode(c & 0x1F)
  if (data === ' ') return '\x00'
  if (data === '?') return '\x7F'
  return data
}

function copySelection() {
  const text = term?.getSelection()
  if (text) copyText(text)
}

// OSC 52 lets apps with mouse tracking (e.g. claude) copy their own selection.
// Format is "<targets>;<base64>"; "?" is a clipboard read, which we refuse.
function handleOsc52(data: string): boolean {
  const payload = data.slice(data.indexOf(';') + 1)
  if (!payload || payload === '?') return true
  try {
    const bytes = Uint8Array.from(atob(payload), c => c.charCodeAt(0))
    copyText(new TextDecoder().decode(bytes))
  }
  catch {
    toast.error('Could not copy to clipboard')
  }
  return true
}

function copyText(text: string) {
  if (!navigator.clipboard) {
    toast.error('Could not copy: clipboard needs HTTPS')
    return
  }
  navigator.clipboard.writeText(text)
    .then(() => toast.success('Copied to clipboard'))
    .catch(() => toast.error('Could not copy to clipboard'))
}

function openUrl(uri: string) {
  if (!/^https?:\/\//i.test(uri)) return
  window.open(uri, '_blank', 'noopener,noreferrer')
}

onMounted(async () => {
  let vm: VM
  try {
    const res = await authFetch(`/vms/${props.vmId}`)
    if (res.status === 404) throw new Error('This VM does not exist, or is not yours.')
    if (!res.ok) throw new Error((await readMessage(res)) || `HTTP ${res.status}`)
    vm = await res.json()
  }
  catch (e) {
    phase.value = 'error'
    message.value = e instanceof Error ? e.message : 'Failed to load this VM'
    return
  }
  emit('vm', vm)

  if (!vm.console_url) {
    phase.value = 'error'
    message.value = 'The host this VM runs on has no domain, so it has no console.'
    return
  }

  term = new Terminal({
    convertEol: false,
    cursorBlink: true,
    fontFamily: 'ui-monospace, SFMono-Regular, Menlo, Consolas, monospace',
    fontSize: props.fontSize ?? 13,
    theme: { ...theme.value },
    linkHandler: { activate: (_e, uri) => openUrl(uri) },
  })
  fit = new FitAddon()
  term.loadAddon(fit)
  term.open(termEl.value!)

  term.onData(data => send(applyModifiers(data)))
  term.onResize(() => sendResize())
  term.parser.registerOscHandler(52, handleOsc52)
  term.loadAddon(new WebLinksAddon((_e, uri) => openUrl(uri)))
  termEl.value!.addEventListener('mousedown', () => {
    window.addEventListener('mouseup', copySelection, { once: true })
  })

  resizeObserver = new ResizeObserver(() => fitAndResize())
  resizeObserver.observe(termEl.value!)

  await connect()
})

onBeforeUnmount(() => {
  resizeObserver?.disconnect()
  resizeObserver = null
  window.removeEventListener('mouseup', copySelection)
  ws?.close(1000, 'page closed')
  ws = null
  term?.dispose()
  term = null
})

defineExpose({ phase, message, connect, disconnect, send, focus, ctrlArmed, shiftArmed })
</script>

<template>
  <div class="flex min-h-0 flex-1 flex-col bg-white p-2 dark:bg-[#09090b]">
    <div
      ref="termEl"
      class="min-h-0 flex-1 overflow-hidden"
      role="application"
      aria-label="Terminal"
    />
  </div>
</template>
