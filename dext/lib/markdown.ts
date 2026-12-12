import MarkdownIt from 'markdown-it'
import { ref } from 'vue'
import type { HighlighterGeneric } from 'shiki'

// html stays off: agent output is untrusted and lands in v-html.
const md = new MarkdownIt({ html: false, linkify: true, breaks: false })

// Agents cite files in the VM with scheme-less links; those open in the files
// panel instead of resolving against the console's URL.
function filePath(href: string): string | null {
  if (!href || href.startsWith('#') || href.startsWith('//') || /^[a-z][\w+.-]*:/i.test(href)) return null
  const path = href.replace(/[?#].*$/, '')
  try {
    return decodeURI(path) || null
  }
  catch {
    return path || null
  }
}

const defaultLink = md.renderer.rules.link_open
md.renderer.rules.link_open = (tokens, idx, options, env, self) => {
  const file = filePath(String(tokens[idx]!.attrGet('href') ?? ''))
  if (file) {
    tokens[idx]!.attrSet('data-file', file)
    tokens[idx]!.attrSet('title', file)
  }
  else {
    tokens[idx]!.attrSet('target', '_blank')
    tokens[idx]!.attrSet('rel', 'noopener noreferrer')
  }
  return defaultLink ? defaultLink(tokens, idx, options, env, self) : self.renderToken(tokens, idx, options)
}

const themes = { light: 'github-light', dark: 'github-dark' }
const cache = new Map<string, string>()
const queued = new Set<string>()

// version bumps when a highlight lands so rendered markdown recomputes.
export const highlightVersion = ref(0)

let highlighter: Promise<HighlighterGeneric<any, any>> | null = null

function getHighlighter() {
  // The javascript engine, as an extension page's CSP refuses oniguruma's wasm.
  highlighter ??= Promise.all([import('shiki/bundle/web'), import('shiki/engine/javascript')]).then(([{ createHighlighter }, { createJavaScriptRegexEngine }]) =>
    createHighlighter({ themes: Object.values(themes), langs: [], engine: createJavaScriptRegexEngine() }),
  )
  return highlighter
}

async function highlight(code: string, lang: string, key: string) {
  try {
    const h = await getHighlighter()
    const { bundledLanguages } = await import('shiki/bundle/web')
    const known = lang in bundledLanguages
    if (known && !h.getLoadedLanguages().includes(lang)) await h.loadLanguage(lang as any)
    cache.set(key, h.codeToHtml(code, { lang: known ? lang : 'text', themes, defaultColor: false }))
    highlightVersion.value++
  }
  catch {
    // Unhighlighted is fine; markdown-it already escaped it.
  }
}

let highlighting = true

md.options.highlight = (code, lang) => {
  if (!lang || !highlighting) return ''
  const key = `${lang}\u0000${code}`
  const hit = cache.get(key)
  if (hit) return hit
  if (!queued.has(key)) {
    queued.add(key)
    void highlight(code, lang.toLowerCase(), key)
  }
  return ''
}

// A block still streaming is rendered plain: every delta would be a new cache
// entry and a new highlight.
export function renderMarkdown(src: string, highlight = true): string {
  highlighting = highlight
  try {
    return md.render(src)
  }
  finally {
    highlighting = true
  }
}
