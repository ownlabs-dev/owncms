import { encodeSegment, request } from '../../shared/api/index.ts'
import type { NewSite, Site, SiteChange } from './types.ts'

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
