import { browser, type Browser } from 'wxt/browser'

export type Content =
  | { type: 'text', text: string }
  | { type: 'image', data: string, mimeType: string }

export interface ToolOutcome {
  content: Content[]
  is_error: boolean
}

type Tab = Browser.tabs.Tab
type Args = Record<string, any>

// Actions run in the user's signed-in browser, so they wait for approval.
export const actionTools = new Set(['navigate', 'click', 'type'])

// dpipe takes 1 MiB per message; JSON and the envelope need headroom.
const maxImageBase64 = 700_000
const maxText = 100_000

class ToolError extends Error {}

const text = (t: string): ToolOutcome => ({ content: [{ type: 'text', text: t }], is_error: false })

export async function resolveTab(id?: unknown): Promise<Tab> {
  if (typeof id === 'number') {
    try {
      return await browser.tabs.get(id)
    }
    catch {
      throw new ToolError(`no tab ${id}; call tabs for the open ones`)
    }
  }
  const [tab] = await browser.tabs.query({ active: true, lastFocusedWindow: true })
  if (!tab?.id) throw new ToolError('no active tab')
  return tab
}

export function hostOf(url?: string): string {
  try {
    return url ? new URL(url).host || url : 'this page'
  }
  catch {
    return url ?? 'this page'
  }
}

// The function runs inside the page, so it cannot close over anything here.
async function inTab<A extends any[], R>(tab: Tab, func: (...args: A) => R, args: A): Promise<Awaited<R>> {
  try {
    const [res] = await browser.scripting.executeScript({ target: { tabId: tab.id! }, func, args })
    return res?.result as Awaited<R>
  }
  catch (e) {
    const why = e instanceof Error ? e.message : String(e)
    throw new ToolError(`could not read ${tab.url ?? 'the tab'}: ${why} (browser pages like chrome:// and the web store are off limits)`)
  }
}

export function describeAction(tool: string, args: Args, tab?: Tab): string {
  const where = tab ? ` on ${hostOf(tab.url)}` : ''
  switch (tool) {
    case 'navigate':
      return `open ${args.url}${args.new_tab ? ' in a new tab' : ''}`
    case 'click':
      return `click ${args.selector}${where}`
    case 'type': {
      const t = String(args.text ?? '')
      return `type "${t.length > 60 ? `${t.slice(0, 60)}…` : t}" into ${args.selector}${where}${args.submit ? ' and submit' : ''}`
    }
    default:
      return `${tool}${where}`
  }
}

export interface ToolEnv {
  upload: (f: File) => Promise<string>
}

export async function runTool(tool: string, args: Args, env: ToolEnv): Promise<ToolOutcome> {
  try {
    switch (tool) {
      case 'tabs': return await tabs()
      case 'page': return await page(args)
      case 'html': return await html(args, env)
      case 'screenshot': return await screenshot(args)
      case 'query': return await query(args)
      case 'navigate': return await navigate(args)
      case 'click': return await click(args)
      case 'type': return await typeInto(args)
      case 'scroll': return await scroll(args)
      default: throw new ToolError(`this extension has no ${tool} tool; it may be older than the vm's dinit`)
    }
  }
  catch (e) {
    return { content: [{ type: 'text', text: e instanceof Error ? e.message : String(e) }], is_error: true }
  }
}

async function tabs(): Promise<ToolOutcome> {
  const all = await browser.tabs.query({})
  const list = all.map(t => ({ id: t.id, window: t.windowId, active: t.active, title: t.title, url: t.url }))
  return text(JSON.stringify(list, null, 2))
}

async function page(args: Args): Promise<ToolOutcome> {
  const tab = await resolveTab(args.tab_id)
  const offset = Math.max(0, Number(args.offset) || 0)
  const max = Math.min(maxText, Math.max(1, Number(args.max_chars) || 40_000))
  const got = await inTab(tab, (offset: number, max: number) => {
    const all = document.body?.innerText ?? ''
    return { selection: String(window.getSelection() ?? ''), text: all.slice(offset, offset + max), total: all.length }
  }, [offset, max])
  const end = offset + got.text.length
  const lines = [`url: ${tab.url}`, `title: ${tab.title}`]
  if (got.selection.trim()) lines.push(`selection:\n${got.selection.slice(0, 10_000)}`)
  lines.push(`text (characters ${offset}–${end} of ${got.total}):\n${got.text}`)
  if (end < got.total) lines.push(`(more: call page with offset=${end})`)
  return text(lines.join('\n'))
}

async function html(args: Args, env: ToolEnv): Promise<ToolOutcome> {
  const tab = await resolveTab(args.tab_id)
  const selector = typeof args.selector === 'string' && args.selector ? args.selector : null
  const doc = await inTab(tab, (selector: string | null) => {
    if (!selector) return `<!doctype html>\n${document.documentElement.outerHTML}`
    return document.querySelector(selector)?.outerHTML ?? null
  }, [selector])
  if (doc == null) throw new ToolError(`nothing on ${tab.url} matches ${selector}`)
  const name = `${hostOf(tab.url).replace(/[^\w.-]/g, '_')}-${Date.now()}.html`
  const path = await env.upload(new File([doc], name, { type: 'text/html' }))
  return text(`Saved ${doc.length} characters of HTML from ${tab.url}${selector ? ` (${selector})` : ''} to ${path}`)
}

async function screenshot(args: Args): Promise<ToolOutcome> {
  let tab = await resolveTab(args.tab_id)
  if (!tab.active) {
    await browser.tabs.update(tab.id!, { active: true })
    await new Promise(r => setTimeout(r, 400))
    tab = await browser.tabs.get(tab.id!)
  }
  let url: string
  try {
    url = await browser.tabs.captureVisibleTab(tab.windowId, { format: 'jpeg', quality: 75 })
  }
  catch (e) {
    throw new ToolError(`could not capture ${tab.url}: ${e instanceof Error ? e.message : e}`)
  }
  const { data, width, height } = await fit(url)
  return {
    content: [
      { type: 'image', data, mimeType: 'image/jpeg' },
      { type: 'text', text: `Screenshot of ${tab.url} (${width}×${height})` },
    ],
    is_error: false,
  }
}

// fit shrinks a capture until it fits in one message to the vm.
async function fit(dataUrl: string): Promise<{ data: string, width: number, height: number }> {
  const img = await createImageBitmap(await (await fetch(dataUrl)).blob())
  let data = dataUrl.slice(dataUrl.indexOf(',') + 1)
  let { width, height } = img
  for (let scale = 1; data.length > maxImageBase64 && scale > 0.2;) {
    scale *= Math.sqrt(maxImageBase64 / data.length) * 0.9
    width = Math.round(img.width * scale)
    height = Math.round(img.height * scale)
    const canvas = new OffscreenCanvas(width, height)
    canvas.getContext('2d')!.drawImage(img, 0, 0, width, height)
    const blob = await canvas.convertToBlob({ type: 'image/jpeg', quality: 0.7 })
    data = await blobBase64(blob)
  }
  return { data, width, height }
}

async function blobBase64(b: Blob): Promise<string> {
  const bytes = new Uint8Array(await b.arrayBuffer())
  let s = ''
  for (let i = 0; i < bytes.length; i += 0x8000) s += String.fromCharCode(...bytes.subarray(i, i + 0x8000))
  return btoa(s)
}

async function query(args: Args): Promise<ToolOutcome> {
  const tab = await resolveTab(args.tab_id)
  const limit = Math.min(200, Math.max(1, Number(args.limit) || 50))
  const got = await inTab(tab, (selector: string, limit: number) => {
    let els: Element[]
    try {
      els = [...document.querySelectorAll(selector)]
    }
    catch {
      return { error: `${selector} is not a valid CSS selector` }
    }
    const keep = ['id', 'class', 'href', 'src', 'name', 'type', 'value', 'placeholder', 'aria-label', 'role', 'title', 'alt']
    return {
      count: els.length,
      items: els.slice(0, limit).map((el) => {
        const attrs: Record<string, string> = {}
        for (const a of keep) {
          const v = el.getAttribute(a)
          if (v) attrs[a] = v.slice(0, 200)
        }
        const t = ((el as HTMLElement).innerText ?? el.textContent ?? '').trim().replace(/\s+/g, ' ')
        return { tag: el.tagName.toLowerCase(), text: t.slice(0, 200), attrs }
      }),
    }
  }, [String(args.selector ?? ''), limit])
  if ('error' in got) throw new ToolError(String(got.error))
  return text(JSON.stringify({ url: tab.url, ...got }, null, 2))
}

async function navigate(args: Args): Promise<ToolOutcome> {
  let url: URL
  try {
    url = new URL(String(args.url))
  }
  catch {
    throw new ToolError(`${args.url} is not a url`)
  }
  if (url.protocol !== 'https:' && url.protocol !== 'http:') throw new ToolError('only http and https urls can be opened')
  const tab = args.new_tab
    ? await browser.tabs.create({ url: url.toString(), active: true })
    : await browser.tabs.update((await resolveTab(args.tab_id)).id!, { url: url.toString() })
  const done = await settled(tab!.id!)
  return text(`${done.status === 'complete' ? 'Loaded' : 'Still loading'} tab ${done.id}: ${done.title} (${done.url})`)
}

async function settled(id: number, timeout = 30_000): Promise<Tab> {
  const until = Date.now() + timeout
  await new Promise(r => setTimeout(r, 300))
  for (;;) {
    const t = await browser.tabs.get(id)
    if (t.status === 'complete' || Date.now() > until) return t
    await new Promise(r => setTimeout(r, 250))
  }
}

async function click(args: Args): Promise<ToolOutcome> {
  const tab = await resolveTab(args.tab_id)
  const got = await inTab(tab, (selector: string) => {
    const el = document.querySelector<HTMLElement>(selector)
    if (!el) return { error: `nothing matches ${selector}` }
    el.scrollIntoView({ block: 'center' })
    el.click()
    return { tag: el.tagName.toLowerCase(), text: (el.innerText ?? '').trim().slice(0, 100) }
  }, [String(args.selector ?? '')])
  if ('error' in got) throw new ToolError(String(got.error))
  const after = await settled(tab.id!, 5_000)
  return text(`Clicked <${got.tag}> "${got.text}". The tab is now at ${after.url}`)
}

async function typeInto(args: Args): Promise<ToolOutcome> {
  const tab = await resolveTab(args.tab_id)
  const got = await inTab(tab, (selector: string, value: string, submit: boolean) => {
    const el = document.querySelector<HTMLElement>(selector)
    if (!el) return { error: `nothing matches ${selector}` }
    el.scrollIntoView({ block: 'center' })
    el.focus()
    if (el instanceof HTMLInputElement || el instanceof HTMLTextAreaElement || el instanceof HTMLSelectElement) {
      // The prototype's setter is what frameworks like React listen behind.
      const setter = Object.getOwnPropertyDescriptor(Object.getPrototypeOf(el), 'value')?.set
      if (setter) setter.call(el, value)
      else el.value = value
    }
    else if (el.isContentEditable) {
      el.textContent = value
    }
    else {
      return { error: `${selector} is a <${el.tagName.toLowerCase()}>, not something to type into` }
    }
    el.dispatchEvent(new Event('input', { bubbles: true }))
    el.dispatchEvent(new Event('change', { bubbles: true }))
    if (submit) {
      const form = (el as HTMLInputElement).form
      if (form) form.requestSubmit()
      else {
        for (const type of ['keydown', 'keypress', 'keyup']) {
          el.dispatchEvent(new KeyboardEvent(type, { key: 'Enter', code: 'Enter', keyCode: 13, bubbles: true }))
        }
      }
    }
    return { tag: el.tagName.toLowerCase() }
  }, [String(args.selector ?? ''), String(args.text ?? ''), !!args.submit])
  if ('error' in got) throw new ToolError(String(got.error))
  const after = args.submit ? await settled(tab.id!, 10_000) : tab
  return text(`Typed into <${got.tag}>${args.submit ? ` and submitted; the tab is now at ${after.url}` : ''}`)
}

async function scroll(args: Args): Promise<ToolOutcome> {
  const tab = await resolveTab(args.tab_id)
  const got = await inTab(tab, (selector: string | null, dy: number | null) => {
    if (selector) {
      const el = document.querySelector(selector)
      if (!el) return { error: `nothing matches ${selector}` }
      el.scrollIntoView({ block: 'start' })
    }
    else {
      window.scrollBy(0, dy ?? Math.round(window.innerHeight * 0.8))
    }
    return { y: Math.round(window.scrollY), height: document.documentElement.scrollHeight, view: window.innerHeight }
  }, [typeof args.selector === 'string' && args.selector ? args.selector : null, typeof args.dy === 'number' ? args.dy : null])
  if ('error' in got) throw new ToolError(String(got.error))
  return text(`Scrolled to y=${got.y} of ${got.height} (viewport ${got.view})`)
}
