import { browser } from 'wxt/browser'
import { settings } from '@/lib/settings'

export interface Container {
  cookieStoreId: string
  name: string
  colorCode: string
}

// Firefox only, so not in WXT's chrome-derived types.
type FirefoxContainers = { contextualIdentities?: { query: (q: object) => Promise<Container[]> } }

const defaultStore = 'firefox-default'
const sessionCookie = 'refresh_token'

// listContainers is empty outside Firefox, and where containers are turned off.
export async function listContainers(): Promise<Container[]> {
  if (!import.meta.env.FIREFOX) return []
  try {
    return await (browser as unknown as FirefoxContainers).contextualIdentities?.query({}) ?? []
  }
  catch {
    return []
  }
}

export async function containerSession(storeId: string) {
  return browser.cookies.get({ url: settings.base, name: sessionCookie, storeId })
}

// Firefox sends only default-container cookies with the extension's own requests,
// so a session started in another container has to be copied over.
export async function adoptSession(storeId: string, previous?: string): Promise<boolean> {
  const c = await containerSession(storeId)
  if (!c || c.value === previous) return false
  await browser.cookies.set({
    url: settings.base,
    storeId: defaultStore,
    name: c.name,
    value: c.value,
    path: c.path,
    secure: c.secure,
    httpOnly: c.httpOnly,
    sameSite: c.sameSite,
    expirationDate: c.expirationDate,
  })
  return true
}
