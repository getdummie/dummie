import { computed, ref, watch } from 'vue'
import { watchDebounced } from '@vueuse/core'
import { emptyChat, type ChatState, type Draft, type Model } from '@/lib/agentChat'
import { useAgentSocket, type AgentSession, type BrowserCall } from '@/lib/agentSocket'
import { actionTools, describeAction, resolveTab, runTool, type ToolOutcome } from '@/lib/browserTools'
import { activeContext, withContext } from '@/lib/context'
import { chatAdapter } from '@/lib/harness'
import { settings } from '@/lib/settings'

const modelKey = (m: { provider: string, id: string }) => `${m.provider}/${m.id}`

export interface Approval {
  call: string
  tool: string
  summary: string
  decide: (allow: boolean) => void
}

export function useChat() {
  const approvals = ref<Approval[]>([])
  const sock = useAgentSocket(c => void answer(c))
  const { phase, error, hello, sessions } = sock

  const activeKey = ref<string | null>(null)
  const activeId = ref<string | null>(null)
  const alive = ref(false)
  const harness = ref(settings.harness)
  const chat = ref<ChatState>(emptyChat())
  const sessionModels = ref<Model[]>([])
  const harnessInfo = computed(() => hello.value?.harnesses.find(h => h.name === harness.value))
  const models = computed(() => (activeKey.value && sessionModels.value.length ? sessionModels.value : harnessInfo.value?.models ?? []))
  const model = ref('')
  const efforts = computed(() => models.value.find(m => modelKey(m) === model.value)?.efforts ?? [])
  const effort = ref('')
  const newCwd = ref('')
  const cwdState = ref<'checking' | 'dir' | 'file' | 'missing' | null>(null)
  const sending = ref(false)
  const actionError = ref<string | null>(null)

  const busyHint = computed(() => harnessInfo.value?.steers
    ? 'a message now steers the running agent'
    : 'a message now waits for this turn')
  const title = computed(() => {
    const s = sessions.value.find(s => s.key === activeKey.value)
    return s?.name || s?.title || (activeKey.value ? 'session' : 'new session')
  })

  sock.on((m) => {
    if (m.t === 'event' && m.key === activeKey.value) chatAdapter(harness.value).applyEvent(chat.value, m.ev)
    if (m.t === 'exit' && m.key === activeKey.value) {
      alive.value = false
      chat.value.busy = false
      if (m.error) actionError.value = `The agent stopped: ${m.error}`
    }
    if (m.t === 'hello') {
      newCwd.value ||= settings.cwds[settings.vmId] || m.cwd
      if (activeId.value) void open({ harness: harness.value, id: activeId.value })
      else pickHarness(settings.harness)
    }
  })

  async function answer(c: BrowserCall) {
    let out: ToolOutcome
    if (actionTools.has(c.tool) && !settings.autoApprove) {
      const tab = c.tool === 'navigate' && c.args.new_tab ? undefined : await resolveTab(c.args.tab_id).catch(() => undefined)
      const allowed = await new Promise<boolean>((resolve) => {
        approvals.value.push({
          call: c.call,
          tool: c.tool,
          summary: describeAction(c.tool, c.args, tab),
          decide: (allow) => {
            approvals.value = approvals.value.filter(a => a.call !== c.call)
            resolve(allow)
          },
        })
      })
      out = allowed
        ? await runTool(c.tool, c.args, { upload: sock.upload })
        : { content: [{ type: 'text', text: 'The user declined this action.' }], is_error: true }
    }
    else {
      out = await runTool(c.tool, c.args, { upload: sock.upload })
    }
    sock.send({ t: 'browser_result', call: c.call, ...out })
  }

  function pickHarness(name: string) {
    if (activeKey.value) return
    harness.value = name
    settings.harness = name
    model.value = settings.models[name] ?? ''
    effort.value = settings.efforts[name] ?? ''
  }

  function connect(vmId: string) {
    reset()
    for (const a of [...approvals.value]) a.decide(false)
    newCwd.value = settings.cwds[vmId] ?? ''
    void sock.connect(vmId)
  }

  function reset() {
    activeKey.value = null
    activeId.value = null
    alive.value = false
    chat.value = emptyChat()
    sessionModels.value = []
    actionError.value = null
  }

  function openSession(s: AgentSession) {
    void open({ harness: s.harness, id: s.id })
  }

  async function open(target: { harness: string, id: string }) {
    actionError.value = null
    try {
      loadOpened(await sock.request({ t: 'open', ...target }))
    }
    catch (e) {
      actionError.value = e instanceof Error ? e.message : 'Could not open the session'
    }
  }

  function loadOpened(res: Record<string, any>) {
    activeKey.value = res.key
    activeId.value = res.id
    harness.value = res.harness
    alive.value = true
    chat.value = chatAdapter(res.harness).fromHistory(res.history, !!res.streaming)
    model.value = res.model ? modelKey(res.model) : ''
    effort.value = res.effort ?? ''
    void loadModels()
  }

  async function loadModels() {
    if (!activeKey.value) return
    try {
      const res = await sock.request({ t: 'models', key: activeKey.value })
      sessionModels.value = res.models ?? []
      if (res.current) model.value = modelKey(res.current)
      effort.value = res.effort ?? ''
    }
    catch {
      sessionModels.value = []
    }
  }

  function startNew() {
    reset()
    pickHarness(settings.harness)
  }

  async function ensureSession(): Promise<string> {
    if (activeKey.value && alive.value) return activeKey.value
    const picked = models.value.find(m => modelKey(m) === model.value)
    const res = activeId.value
      ? await sock.request({ t: 'open', harness: harness.value, id: activeId.value })
      : await sock.request({
          t: 'open',
          harness: harness.value,
          cwd: newCwd.value.trim(),
          model: picked && { provider: picked.provider, id: picked.id },
          effort: efforts.value.includes(effort.value) ? effort.value : '',
        })
    if (!activeId.value) settings.cwds[settings.vmId] = newCwd.value.trim()
    loadOpened(res)
    return res.key
  }

  async function send(draft: Draft) {
    sending.value = true
    actionError.value = null
    try {
      const key = await ensureSession()
      const attachments = await Promise.all(draft.files.map(async f => ({
        path: await sock.upload(f),
        mime: f.type || 'application/octet-stream',
      })))
      const ctx = await activeContext().catch(() => null)
      await sock.request({ t: 'prompt', key, text: withContext(draft.text, ctx), attachments })
    }
    catch (e) {
      actionError.value = e instanceof Error ? e.message : 'Could not send the message'
    }
    finally {
      sending.value = false
    }
  }

  async function stop() {
    if (!activeKey.value) return
    try {
      await sock.request({ t: 'abort', key: activeKey.value })
    }
    catch (e) {
      actionError.value = e instanceof Error ? e.message : 'Could not stop the agent'
    }
  }

  async function setModel(key: string) {
    const m = models.value.find(m => modelKey(m) === key)
    if (!m) return
    try {
      if (activeKey.value && alive.value) {
        await sock.request({ t: 'set_model', key: activeKey.value, model: { provider: m.provider, id: m.id } })
      }
      model.value = key
      settings.models[harness.value] = key
    }
    catch (e) {
      actionError.value = e instanceof Error ? e.message : 'Could not switch the model'
    }
  }

  async function setEffort(level: string) {
    if (!efforts.value.includes(level)) return
    try {
      if (activeKey.value && alive.value) await sock.request({ t: 'set_effort', key: activeKey.value, effort: level })
      effort.value = level
      settings.efforts[harness.value] = level
    }
    catch (e) {
      actionError.value = e instanceof Error ? e.message : 'Could not change the effort'
    }
  }

  async function checkCwd() {
    const path = newCwd.value.trim()
    if (activeKey.value || !path || phase.value !== 'open') {
      cwdState.value = null
      return
    }
    cwdState.value = 'checking'
    try {
      const st = await sock.request({ t: 'stat', path })
      cwdState.value = st.dir ? 'dir' : st.exists ? 'file' : 'missing'
    }
    catch {
      cwdState.value = null
    }
  }

  watchDebounced([newCwd, phase, activeKey], checkCwd, { debounce: 300, immediate: true })

  async function createCwd() {
    try {
      const res = await sock.request({ t: 'mkdir', path: newCwd.value.trim() })
      newCwd.value = res.path
      await checkCwd()
    }
    catch (e) {
      actionError.value = e instanceof Error ? e.message : 'Could not create the directory'
    }
  }

  watch(() => settings.autoApprove, (on) => {
    if (on) for (const a of [...approvals.value]) a.decide(true)
  })

  return {
    phase,
    error,
    hello,
    sessions,
    activeKey,
    harness,
    harnessInfo,
    chat,
    models,
    model,
    efforts,
    effort,
    newCwd,
    cwdState,
    sending,
    actionError,
    busyHint,
    title,
    approvals,
    connect,
    close: sock.close,
    pickHarness,
    openSession,
    startNew,
    send,
    stop,
    setModel,
    setEffort,
    createCwd,
  }
}

export type Chat = ReturnType<typeof useChat>
