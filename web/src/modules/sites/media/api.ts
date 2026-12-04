import { encodeSegment, request } from '../../../shared/api/index.ts'
import type { MediaKind, MediaList, Medium } from './types.ts'

// Query keys: one key always means the same loader.
export const mediaKey = (site: string, kind: MediaKind, offset: number, limit: number) => ['sites', site, 'media', kind, offset, limit] as const
export const mediumKey = (site: string, id: string) => ['sites', site, 'medium', id] as const

const mediaPath = (site: string) => `/sites/${encodeSegment(site)}/media`

export async function listMedia(site: string, kind: MediaKind, offset: number, limit: number): Promise<MediaList> {
  const query = new URLSearchParams({ limit: String(limit), offset: String(offset) })
  if (kind) query.set('kind', kind)
  const list = await request<MediaList>(`${mediaPath(site)}?${query}`)
  return { media: list.media ?? [], total: list.total ?? 0 }
}

export const getMedium = (site: string, id: string) => request<Medium>(`${mediaPath(site)}/${encodeSegment(id)}`)

// The alternative texts go before the file, so the server has them when the file arrives.
export function uploadMedium({ site, file, alt }: { site: string; file: File; alt?: Record<string, string> }) {
  const form = new FormData()
  for (const [lang, text] of Object.entries(alt ?? {})) {
    if (text.trim()) form.append(`alt.${lang}`, text)
  }
  form.append('file', file, file.name)
  return request<Medium>(mediaPath(site), { method: 'POST', formData: form })
}

export type MediumChange = { version: number; name?: string; alt?: Record<string, string> }

export const updateMedium = ({ site, id, ...change }: MediumChange & { site: string; id: string }) =>
  request<Medium>(`${mediaPath(site)}/${encodeSegment(id)}`, { method: 'PATCH', body: change })

export const deleteMedium = ({ site, id }: { site: string; id: string }) =>
  request<void>(`${mediaPath(site)}/${encodeSegment(id)}`, { method: 'DELETE' })

// Where the administration shows a medium's content (thumbnails, previews).
export const mediumFileHref = (site: string, id: string) => `/api${mediaPath(site)}/${encodeSegment(id)}/file`

// Images the server can resize are shown from a smaller copy in a web format, so a page of thumbnails
// doesn't load every photo in full.
const RESIZABLE = ['image/jpeg', 'image/png', 'image/webp', 'image/avif']

export const mediumThumbHref = (site: string, medium: { id: string; type: string }) =>
  RESIZABLE.includes(medium.type) ? `${mediumFileHref(site, medium.id)}?w=640&format=webp` : mediumFileHref(site, medium.id)
