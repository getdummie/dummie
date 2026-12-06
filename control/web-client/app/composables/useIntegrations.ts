export interface Integration {
  id: string
  name: string
  kind: string
  account: string
  connected: boolean
  suspended: boolean
  all_repos: boolean
  all_reposable: boolean
  readonly: boolean
  repo_count: number
  vm_count: number
  repos?: string[]
  // Set for gitlab: the admin's instance name, which is also its subdomain.
  instance?: string
  base_url?: string
  flavor?: GitFlavor
  // Set for an http proxy. Header values are write-only, so only names come back.
  target_url?: string
  methods?: HTTPMethod[]
  verify_tls?: boolean
  header_names?: string[]
  created_at: string
}

export const HTTP_METHODS = ['GET', 'POST', 'PUT', 'PATCH', 'DELETE', 'HEAD', 'OPTIONS'] as const
export type HTTPMethod = typeof HTTP_METHODS[number]

// value undefined keeps the stored one for that header name.
export interface HTTPProxyBody {
  target_url: string
  methods: HTTPMethod[]
  verify_tls: boolean
  headers: { name: string, value?: string }[]
}

export function proxyHost(name: string, domain: string): string {
  return `${name}-u.int.${domain}`
}

// gitea stands for forgejo too: same api, same token.
export type GitFlavor = 'gitlab' | 'gitea'

export function flavorLabel(f?: string): string {
  return f === 'gitea' ? 'Forgejo / Gitea' : 'GitLab'
}

export interface GitLabInstance {
  id: string
  name: string
  base_url: string
  flavor: GitFlavor
  updated_at: string
}

// Both answer at github.int.<domain>, so a VM may hold only one of the two.
export function isGitHubKind(kind?: string): boolean {
  return kind === 'github' || kind === 'github-token'
}

export interface IntegrationVM {
  id: string
  name: string
  ip: string
  // Empty means this VM inherits every repository the integration covers.
  repos: string[]
}

export interface OwnedVM {
  id: string
  name: string
  status: string
  url: string
}

// integrationHost is what a guest clones from. The fleet domain is the VM's own
// hostname minus its name, the same derivation the VM page uses.
export function integrationHost(vm: OwnedVM | null | undefined, name = 'github'): string {
  if (!vm?.url) return ''
  let host: string
  try {
    host = new URL(vm.url).hostname
  }
  catch {
    return ''
  }
  const tld = vm.name && host.startsWith(`${vm.name}.`) ? host.slice(vm.name.length + 1) : host
  return tld ? `${name}.int.${tld}` : ''
}

export function useIntegrations() {
  const { authFetch } = useAuth()

  async function message(res: Response): Promise<string | null> {
    try {
      const b = await res.json()
      return typeof b?.message === 'string' ? b.message : null
    }
    catch {
      return null
    }
  }

  async function request<T>(path: string, init?: RequestInit): Promise<T> {
    const res = await authFetch(path, init)
    if (!res.ok) throw new Error((await message(res)) || `HTTP ${res.status}`)
    if (res.status === 204) return undefined as T
    return await res.json() as T
  }

  function json(method: string, body: unknown): RequestInit {
    return { method, headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) }
  }

  return {
    list: () => request<{ items: Integration[] }>('/integrations').then(d => d.items ?? []),
    get: (id: string) => request<Integration>(`/integrations/${id}`),
    create: (name: string) => request<Integration>('/integrations', json('POST', { name })),
    createGitLab: (body: { name: string, instance_id: string, token: string, readonly: boolean }) =>
      request<Integration>('/integrations', json('POST', { kind: 'gitlab', ...body })),
    createGitHubToken: (body: { name: string, token: string, readonly: boolean }) =>
      request<Integration>('/integrations', json('POST', { kind: 'github-token', ...body })),
    setGitHubToken: (id: string, token: string) =>
      request<void>(`/integrations/${id}/github-token/token`, json('PUT', { token })),
    createHTTP: (body: HTTPProxyBody & { name: string }) =>
      request<Integration>('/integrations', json('POST', { kind: 'http', ...body })),
    updateHTTP: (id: string, body: HTTPProxyBody) =>
      request<void>(`/integrations/${id}/http`, json('PUT', body)),
    setGitLabToken: (id: string, token: string) =>
      request<void>(`/integrations/${id}/gitlab/token`, json('PUT', { token })),
    githubAppConfigured: () =>
      request<{ configured: boolean }>('/integrations/github-app').then(d => d.configured),
    gitlabInstances: () =>
      request<{ items: GitLabInstance[] }>('/integrations/gitlab-instances').then(d => d.items ?? []),
    update: (id: string, patch: { all_repos: boolean, readonly: boolean }) =>
      request<void>(`/integrations/${id}`, json('PATCH', patch)),
    remove: (id: string) => request<void>(`/integrations/${id}`, { method: 'DELETE' }),

    installURL: (id: string) =>
      request<{ url: string }>(`/integrations/${id}/github/install`).then(d => d.url),
    manageURL: (id: string) =>
      request<{ url: string }>(`/integrations/${id}/github/manage`).then(d => d.url),
    availableRepos: (id: string) =>
      request<{ items: string[] }>(`/integrations/${id}/available-repos`).then(d => d.items ?? []),
    repoChoices: (id: string) =>
      request<{ items?: string[], public?: string[] }>(`/integrations/${id}/available-repos`)
        .then(d => ({ items: d.items ?? [], public: d.public ?? [] })),
    setRepos: (id: string, repos: string[]) =>
      request<void>(`/integrations/${id}/repos`, json('PUT', { repos })),

    attachedVMs: (id: string) =>
      request<{ items: IntegrationVM[] }>(`/integrations/${id}/vms`).then(d => d.items ?? []),
    attach: (id: string, vmID: string) =>
      request<void>(`/integrations/${id}/vms/${vmID}`, { method: 'POST' }),
    detach: (id: string, vmID: string) =>
      request<void>(`/integrations/${id}/vms/${vmID}`, { method: 'DELETE' }),
    setVMRepos: (id: string, vmID: string, repos: string[]) =>
      request<void>(`/integrations/${id}/vms/${vmID}/repos`, json('PUT', { repos })),

    ownedVMs: () =>
      request<{ items: OwnedVM[] }>('/vms?limit=200').then(d => d.items ?? []),
  }
}
