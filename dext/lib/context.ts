import { browser } from 'wxt/browser'

export interface PageContext {
  url: string
  title: string
  selection?: string
}

const open = '<browser_context>'
const close = '</browser_context>'
const tail = new RegExp(`\\s*${open}[\\s\\S]*?${close}\\s*$`)

// activeContext is the page the user is looking at as they send, if any.
export async function activeContext(): Promise<PageContext | null> {
  const [tab] = await browser.tabs.query({ active: true, lastFocusedWindow: true })
  if (!tab?.url) return null
  const ctx: PageContext = { url: tab.url, title: tab.title ?? '' }
  try {
    const [res] = await browser.scripting.executeScript({
      target: { tabId: tab.id! },
      func: () => String(window.getSelection() ?? ''),
    })
    const sel = String(res?.result ?? '').trim()
    if (sel) ctx.selection = sel.slice(0, 20_000)
  }
  catch {
    // Browser pages cannot be scripted; the url and title still help.
  }
  return ctx
}

// withContext goes after the text: harnesses title a session by its first prompt.
export function withContext(text: string, ctx: PageContext | null): string {
  if (!ctx) return text
  const lines = [
    open,
    'The user is writing from the dummie browser extension. The dummie_browser tools can read this page (page, html, screenshot, query) or act on it.',
    `url: ${ctx.url}`,
    `title: ${ctx.title}`,
  ]
  if (ctx.selection) lines.push(`selection:\n${ctx.selection}`)
  lines.push(close)
  return `${text}\n\n${lines.join('\n')}`
}

// splitContext takes the block back off a prompt, for showing it as a chip.
export function splitContext(text: string): { text: string, page: PageContext | null } {
  const m = tail.exec(text)
  if (!m) return { text, page: null }
  const body = m[0]
  const field = (k: string) => new RegExp(`^${k}: (.*)$`, 'm').exec(body)?.[1] ?? ''
  return { text: text.slice(0, m.index), page: { url: field('url'), title: field('title') } }
}
