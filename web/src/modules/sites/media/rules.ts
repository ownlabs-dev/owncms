import type { Medium } from './types.ts'

export function isImage(medium: Pick<Medium, 'type'>): boolean {
  return medium.type.startsWith('image/')
}

// What kind of file it is, in words.
const KINDS: Record<string, string> = {
  'image/jpeg': 'JPEG image',
  'image/png': 'PNG image',
  'image/gif': 'GIF image',
  'image/webp': 'WebP image',
  'image/avif': 'AVIF image',
  'image/svg+xml': 'Drawing (SVG)',
  'application/pdf': 'PDF document',
  'video/mp4': 'Video',
  'video/webm': 'Video',
  'audio/mpeg': 'Audio',
  'audio/wav': 'Audio',
  'text/plain': 'Text',
  'text/csv': 'Table (CSV)',
  'application/zip': 'ZIP archive',
  'application/vnd.openxmlformats-officedocument.wordprocessingml.document': 'Word document',
  'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet': 'Excel spreadsheet',
  'application/vnd.openxmlformats-officedocument.presentationml.presentation': 'PowerPoint presentation',
}

export function kindLabel(type: string): string {
  return KINDS[type] ?? (type.startsWith('image/') ? 'Image' : 'File')
}

// A size for people: "820 KB", "3.4 MB".
export function sizeText(bytes: number): string {
  if (bytes >= 1024 * 1024) return `${(bytes / (1024 * 1024)).toFixed(1)} MB`
  if (bytes >= 1024) return `${Math.floor(bytes / 1024)} KB`
  return `${bytes} bytes`
}

export function dimensions(medium: Pick<Medium, 'width' | 'height'>): string {
  return medium.width && medium.height ? `${medium.width} × ${medium.height}` : ''
}

// One line about a medium: kind, size and, for images, their size in pixels.
export function mediumFacts(medium: Pick<Medium, 'type' | 'size' | 'width' | 'height'>): string {
  return [kindLabel(medium.type), sizeText(medium.size), dimensions(medium)].filter(Boolean).join(' · ')
}

// Where websites get the file.
export function mediumAddress(origin: string, site: string, medium: Pick<Medium, 'id' | 'name'>): string {
  return `${origin}/content/${encodeURIComponent(site)}/media/${encodeURIComponent(medium.id)}/${encodeURIComponent(medium.name)}`
}

// The alternative text to show for a medium: in the language asked for, else in any.
export function altText(medium: Pick<Medium, 'alt' | 'name'>, language: string): string {
  return medium.alt[language] || Object.values(medium.alt)[0] || ''
}

// What can be uploaded, for the file chooser (the server checks the content itself).
export const ACCEPT =
  'image/jpeg,image/png,image/gif,image/webp,image/avif,image/svg+xml,application/pdf,video/mp4,video/webm,audio/mpeg,audio/wav,text/plain,text/csv,.md,.csv,application/zip,.docx,.xlsx,.pptx'

export function fileNameProblem(name: string): string | null {
  if (!name.trim()) return 'Enter a file name.'
  if (name.trim().length > 200) return 'Use at most 200 characters.'
  if (/[/\\]/.test(name)) return 'A file name has no slashes.'
  return null
}
