import { ref, shallowRef } from 'vue'
import { agentToken } from '@/lib/api'
import type { Model } from '@/lib/agentChat'

export type AgentPhase = 'idle' | 'connecting' | 'open' | 'closed' | 'error'

export interface AgentHarness {
  name: string
  available: boolean
  error?: string
  steers: boolean
  renames: boolean
  models: Model[]
}

export interface AgentHello {
  version: string
  home: string
  cwd: string
  harnesses: AgentHarness[]
  browser_tools?: boolean
}

export interface AgentSession {
  key: string
  id: string
  cwd: string
  name?: string
  title?: string
  created: string
  updated: number
  harness: string
  live: boolean
  streaming: boolean
}

export interface BrowserCall {
  call: string
  tool: string
  args: Record<string, any>
}

type Msg = Record<string, any>
type Pending = { resolve: (m: Msg) => void, reject: (e: Error) => void }

const replyTypes = new Set(['opened', 'models', 'uploaded', 'upload_ack', 'ok', 'sessions', 'stat', 'ls'])
// Base64 grows a chunk by a third, and dpipe takes 1 MiB per message.
const uploadChunk = 512 * 1024
const maxBackoff = 15_000

// The console's agent socket, trimmed to chat, which also answers the
// agent's browser tool calls.
export function useAgentSocket(onBrowserCall: (c: BrowserCall) => void) {
  const phase = ref<AgentPhase>('idle')
  const error = ref<string | null>(null)
  const hello = shallowRef<AgentHello | null>(null)
  const sessions = shallowRef<AgentSession[]>([])

  const listeners = new Set<(m: Msg) => void>()
  const pending = new Map<string, Pending>()
  let ws: WebSocket | null = null
  let vmId = ''
  let seq = 0
  let backoff = 1000
  let closedByUs = false
  let retry: ReturnType<typeof setTimeout> | null = null

  async function connect(id: string) {
    close()
    vmId = id
    closedByUs = false
    hello.value = null
    sessions.value = []
    if (!id) {
      phase.value = 'idle'
      return
    }
    phase.value = 'connecting'
    let creds: { url: string, token: string }
    try {
      creds = await agentToken(id)
    }
    catch (e) {
      if (vmId === id) fail(e instanceof Error ? e.message : 'Could not get permission to open the agent')
      return
    }
    if (vmId !== id || closedByUs) return

    const url = new URL(creds.url)
    url.searchParams.set('token', creds.token)
    const sock = new WebSocket(url.toString())
    ws = sock

    sock.onopen = () => {
      backoff = 1000
      phase.value = 'open'
      error.value = null
      send({ t: 'hello', browser: true })
    }
    sock.onmessage = ev => typeof ev.data === 'string' && receive(JSON.parse(ev.data))
    sock.onclose = (ev) => {
      if (ws !== sock) return
      ws = null
      for (const p of pending.values()) p.reject(new Error('the connection to the vm closed'))
      pending.clear()
      if (closedByUs || phase.value === 'error') return
      phase.value = 'closed'
      if (!error.value && ev.reason) error.value = ev.reason
      retry = setTimeout(() => void connect(id), backoff)
      backoff = Math.min(backoff * 2, maxBackoff)
    }
  }

  function fail(msg: string) {
    phase.value = 'error'
    error.value = msg
  }

  function receive(m: Msg) {
    if (m.req && pending.has(m.req) && (replyTypes.has(m.t) || m.t === 'error')) {
      const p = pending.get(m.req)!
      pending.delete(m.req)
      if (m.t === 'error') p.reject(new Error(m.message || 'the agent refused the request'))
      else p.resolve(m)
    }
    switch (m.t) {
      case 'hello':
        hello.value = m as unknown as AgentHello
        send({ t: 'sessions' })
        break
      case 'sessions':
        sessions.value = m.sessions ?? []
        break
      case 'browser_call':
        onBrowserCall({ call: m.call, tool: m.tool, args: m.args ?? {} })
        break
      case 'error':
        if (!m.req && m.code) fail(m.message)
        break
    }
    for (const l of listeners) l(m)
  }

  function send(m: Msg) {
    if (ws?.readyState === WebSocket.OPEN) ws.send(JSON.stringify(m))
  }

  function request(m: Msg): Promise<Msg> {
    return new Promise((resolve, reject) => {
      if (ws?.readyState !== WebSocket.OPEN) {
        reject(new Error('not connected to the vm'))
        return
      }
      const req = `r${++seq}`
      pending.set(req, { resolve, reject })
      ws.send(JSON.stringify({ ...m, req }))
    })
  }

  async function upload(file: File): Promise<string> {
    const req = `u${++seq}`
    for (let off = 0; off < file.size || off === 0; off += uploadChunk) {
      const chunk = new Uint8Array(await file.slice(off, off + uploadChunk).arrayBuffer())
      const last = off + uploadChunk >= file.size
      const reply = await new Promise<Msg>((resolve, reject) => {
        if (ws?.readyState !== WebSocket.OPEN) return reject(new Error('not connected to the vm'))
        pending.set(req, { resolve, reject })
        ws.send(JSON.stringify({ t: 'upload', req, name: file.name, data: toBase64(chunk), last }))
      })
      if (last) return reply.path as string
    }
    throw new Error('upload did not finish')
  }

  function on(fn: (m: Msg) => void) {
    listeners.add(fn)
    return () => listeners.delete(fn)
  }

  function close() {
    closedByUs = true
    if (retry) clearTimeout(retry)
    retry = null
    const sock = ws
    ws = null
    for (const p of pending.values()) p.reject(new Error('the connection to the vm closed'))
    pending.clear()
    sock?.close(1000, 'closed by the user')
  }

  return { phase, error, hello, sessions, connect, close, send, request, upload, on }
}

export type AgentSocket = ReturnType<typeof useAgentSocket>

function toBase64(bytes: Uint8Array): string {
  let s = ''
  for (let i = 0; i < bytes.length; i += 0x8000) {
    s += String.fromCharCode(...bytes.subarray(i, i + 0x8000))
  }
  return btoa(s)
}
