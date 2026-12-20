import { settings } from '@/lib/settings'

export interface AuthUser {
  id: string
  username: string
  email: string
  first_name: string
  last_name: string
  user_type: string
}

export interface OIDCProvider {
  slug: string
  display_name: string
}

export interface VM {
  id: string
  name: string
  status: string
  host?: string
}

export class ApiError extends Error {
  constructor(message: string, readonly status: number) {
    super(message)
  }
}

const api = (path: string) => `${settings.base}/api/v1${path}`

// normalizeBase turns what the user typed into an origin, https unless they said otherwise.
export function normalizeBase(raw: string): string {
  const s = raw.trim()
  const url = new URL(/^[a-z][\w+.-]*:\/\//i.test(s) ? s : `https://${s}`)
  if (url.protocol !== 'https:' && url.protocol !== 'http:') throw new Error('Use an http or https URL')
  return url.origin
}

export async function checkBase(origin: string) {
  let res: Response
  try {
    res = await fetch(`${origin}/api/v1/health`)
  }
  catch {
    throw new Error(`Could not reach ${origin}`)
  }
  const body = res.ok ? await res.json().catch(() => null) : null
  if (body?.status !== 'ok') throw new Error(`${origin} does not look like a dummie server`)
}

export async function message(res: Response): Promise<string | null> {
  try {
    const b = await res.json()
    return typeof b?.message === 'string' ? b.message : null
  }
  catch {
    return null
  }
}

function post(path: string, body?: unknown) {
  return fetch(api(path), {
    method: 'POST',
    credentials: 'include',
    headers: { 'Content-Type': 'application/json' },
    body: body === undefined ? undefined : JSON.stringify(body),
  })
}

// refresh trades the refresh cookie for a fresh access cookie; null when signed out.
export async function refresh(): Promise<AuthUser | null> {
  try {
    const res = await post('/token_refresh')
    if (!res.ok) return null
    return (await res.json()).user as AuthUser
  }
  catch {
    return null
  }
}

export async function signin(identifier: string, password: string): Promise<AuthUser> {
  const res = await post('/signin', { identifier, password })
  if (!res.ok) throw new Error((await message(res)) || 'Invalid credentials')
  return (await res.json()).user as AuthUser
}

export async function signout() {
  try {
    await post('/signout')
  }
  catch {
  }
}

export async function oidcProviders(): Promise<OIDCProvider[]> {
  try {
    const res = await fetch(api('/oidc/providers'), { credentials: 'include' })
    if (!res.ok) return []
    return (await res.json())?.items ?? []
  }
  catch {
    return []
  }
}

export function oidcStartURL(slug: string): string {
  return api(`/oidc/${encodeURIComponent(slug)}/start?redirect=/`)
}

export async function authFetch(path: string, init: RequestInit = {}): Promise<Response> {
  const opts: RequestInit = { credentials: 'include', ...init }
  let res = await fetch(api(path), opts)
  if (res.status === 401 && await refresh()) res = await fetch(api(path), opts)
  if (res.status === 401) throw new ApiError('Your dummie session has ended; sign in again', 401)
  return res
}

export async function listVMs(): Promise<VM[]> {
  const out: VM[] = []
  for (let offset = 0; offset < 1000; offset += 100) {
    const res = await authFetch(`/vms?limit=100&offset=${offset}`)
    if (!res.ok) throw new ApiError((await message(res)) || `HTTP ${res.status}`, res.status)
    const page = await res.json()
    out.push(...(page.items ?? []))
    if (out.length >= page.total || !page.items?.length) break
  }
  return out
}

export async function agentToken(vmId: string): Promise<{ url: string, token: string }> {
  const res = await authFetch(`/vms/${vmId}/agent-token`, { method: 'POST' })
  if (!res.ok) throw new ApiError((await message(res)) || `HTTP ${res.status}`, res.status)
  return res.json()
}
