import { encodeSegment, request } from '../../../shared/api/index.ts'
import type { ContentType, Diff, Entry, EntryList, Revision, RevisionList, Schema, SearchResults, Values } from './types.ts'

// Query keys: one key always means the same loader. The sidebar shares typesKey with the pages.
export const typesKey = (site: string) => ['sites', site, 'types'] as const
export const typeKey = (site: string, type: string) => ['sites', site, 'types', type] as const
export const entriesKey = (site: string, type: string, status: string, offset: number, limit: number) =>
  ['sites', site, 'entries', type, status, offset, limit] as const
export const entryKey = (site: string, id: string) => ['sites', site, 'entry', id] as const
export const revisionsKey = (site: string, id: string, limit: number) => ['sites', site, 'entry', id, 'revisions', limit] as const
export const revisionKey = (site: string, id: string, number: number) => ['sites', site, 'entry', id, 'revision', number] as const
export const searchKey = (site: string, words: string, offset: number, limit: number) =>
  ['sites', site, 'search', words, offset, limit] as const
export const diffKey = (site: string, id: string, from: number, to: number) => ['sites', site, 'entry', id, 'diff', from, to] as const

const sitePath = (site: string) => `/sites/${encodeSegment(site)}`

export async function listTypes(site: string): Promise<ContentType[]> {
  return (await request<ContentType[] | null>(`${sitePath(site)}/types`)) ?? []
}

export const getType = (site: string, type: string) => request<ContentType>(`${sitePath(site)}/types/${encodeSegment(type)}`)

export type NewType = { key: string; name: string; description: string; schema: Schema }

export const createType = ({ site, ...type }: NewType & { site: string }) =>
  request<ContentType>(`${sitePath(site)}/types`, { method: 'POST', body: type })

export type TypeChange = { version: number; name?: string; description?: string; schema?: Schema; confirm?: boolean }

export const updateType = ({ site, type, ...change }: TypeChange & { site: string; type: string }) =>
  request<ContentType>(`${sitePath(site)}/types/${encodeSegment(type)}`, { method: 'PATCH', body: change })

export const deleteType = ({ site, type, confirm }: { site: string; type: string; confirm: string }) =>
  request<void>(`${sitePath(site)}/types/${encodeSegment(type)}`, { method: 'DELETE', body: { confirm } })

export async function listEntries(site: string, type: string, status: string, offset: number, limit: number): Promise<EntryList> {
  const query = new URLSearchParams({ limit: String(limit), offset: String(offset) })
  if (status) query.set('status', status)
  const list = await request<EntryList>(`${sitePath(site)}/types/${encodeSegment(type)}/entries?${query}`)
  return { entries: list.entries ?? [], total: list.total ?? 0 }
}

export const getEntry = (site: string, id: string) => request<Entry>(`${sitePath(site)}/entries/${encodeSegment(id)}`)

export type NewEntry = { values: Values; slug?: string; publish?: boolean; reason?: string }

export const createEntry = ({ site, type, ...entry }: NewEntry & { site: string; type: string }) =>
  request<Entry>(`${sitePath(site)}/types/${encodeSegment(type)}/entries`, { method: 'POST', body: entry })

export type EntryChange = { version: number; values?: Values; replace?: boolean; slug?: string; reason?: string }

export const updateEntry = ({ site, id, ...change }: EntryChange & { site: string; id: string }) =>
  request<Entry>(`${sitePath(site)}/entries/${encodeSegment(id)}`, { method: 'PATCH', body: change })

export type EntryAction = 'publish' | 'unpublish' | 'archive' | 'unarchive' | 'restore'

export const entryAction = ({ site, id, action, version, reason }: { site: string; id: string; action: EntryAction; version?: number; reason?: string }) =>
  request<Entry>(`${sitePath(site)}/entries/${encodeSegment(id)}/${action}`, { method: 'POST', body: { version, reason } })

export const deleteEntry = ({ site, id, reason }: { site: string; id: string; reason?: string }) =>
  request<void>(`${sitePath(site)}/entries/${encodeSegment(id)}`, { method: 'DELETE', body: { reason } })

export async function listRevisions(site: string, id: string, limit: number): Promise<RevisionList> {
  const list = await request<RevisionList>(`${sitePath(site)}/entries/${encodeSegment(id)}/revisions?limit=${limit}`)
  return { revisions: list.revisions ?? [], total: list.total ?? 0 }
}

export const getRevision = (site: string, id: string, number: number) =>
  request<Revision>(`${sitePath(site)}/entries/${encodeSegment(id)}/revisions/${number}`)

export async function diffRevisions(site: string, id: string, from: number, to: number): Promise<Diff> {
  const d = await request<Diff>(`${sitePath(site)}/entries/${encodeSegment(id)}/diff?from=${from}&to=${to}`)
  return { ...d, fields: d.fields ?? [] }
}

export const revertEntry = ({ site, id, revision, version, reason }: { site: string; id: string; revision: number; version: number; reason?: string }) =>
  request<Entry>(`${sitePath(site)}/entries/${encodeSegment(id)}/revert`, { method: 'POST', body: { revision, version, reason } })

// The drafts of a site's entries with every word (each also as the start of a longer word).
export async function searchEntries(site: string, words: string, offset: number, limit: number): Promise<SearchResults> {
  const query = new URLSearchParams({ q: words, limit: String(limit), offset: String(offset) })
  const found = await request<SearchResults>(`${sitePath(site)}/search?${query}`)
  return { results: found.results ?? [], total: found.total ?? 0 }
}
