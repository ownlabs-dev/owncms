import { encodeSegment, request } from '../../shared/api/index.ts'
import type { KeyKind, NewSite, NewWebsiteKey, Site, SiteChange, WebsiteKey } from './types.ts'

// One key for the list of sites: the sidebar's rail and the pages share it.
export const sitesKey = ['sites'] as const

export async function listSites(): Promise<Site[]> {
  return (await request<Site[] | null>('/sites')) ?? []
}

export const createSite = (site: NewSite) => request<Site>('/sites', { method: 'POST', body: site })

export const updateSite = ({ id, ...change }: SiteChange & { id: string }) =>
  request<Site>(`/sites/${encodeSegment(id)}`, { method: 'PATCH', body: change })

export const deleteSite = ({ id, confirm }: { id: string; confirm: string }) =>
  request<void>(`/sites/${encodeSegment(id)}`, { method: 'DELETE', body: { confirm } })

// The keys websites read a site's content with.
export const keysKey = (siteId: string) => ['sites', siteId, 'keys'] as const

export async function listKeys(siteId: string): Promise<WebsiteKey[]> {
  return (await request<WebsiteKey[] | null>(`/sites/${encodeSegment(siteId)}/keys`)) ?? []
}

export const createKey = ({ siteId, name, kind }: { siteId: string; name: string; kind: KeyKind }) =>
  request<NewWebsiteKey>(`/sites/${encodeSegment(siteId)}/keys`, { method: 'POST', body: { name, kind } })

export const deleteKey = ({ siteId, id }: { siteId: string; id: string }) =>
  request<void>(`/sites/${encodeSegment(siteId)}/keys/${encodeSegment(id)}`, { method: 'DELETE' })
