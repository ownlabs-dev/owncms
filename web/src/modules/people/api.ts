import { encodeSegment, request } from '../../shared/api/index.ts'
import type { User } from '../../shared/session/index.ts'

export const peopleKey = ['people'] as const

export async function listPeople(): Promise<User[]> {
  return (await request<User[] | null>('/people')) ?? []
}

// What a person may do: their role, and all sites or only the sites listed (by id).
export type Access = { role: 'admin' | 'editor'; all_sites: boolean; sites: string[] }

export const addPerson = (input: { email: string; password: string; access: Access }) =>
  request<User>('/people', { method: 'POST', body: { email: input.email, password: input.password, ...input.access } })

export const setAccess = (input: { id: string; access: Access }) =>
  request<User>(`/people/${encodeSegment(input.id)}/access`, { method: 'PUT', body: input.access })

export const setPassword = (input: { id: string; password: string }) =>
  request<void>(`/people/${encodeSegment(input.id)}/password`, { method: 'PUT', body: { password: input.password } })

export const removePerson = (id: string) => request<void>(`/people/${encodeSegment(id)}`, { method: 'DELETE' })

// The sites to choose from, loaded here: modules never import from each other.
export type SiteChoice = { id: string; name: string }

export const siteChoicesKey = ['people', 'site-choices'] as const

export async function listSiteChoices(): Promise<SiteChoice[]> {
  const list = (await request<SiteChoice[] | null>('/sites')) ?? []
  return list.map((site) => ({ id: site.id, name: site.name }))
}
