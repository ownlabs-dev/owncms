// An image or file of a site, as the server describes it.
export type Medium = {
  id: string
  site: string
  name: string
  type: string
  size: number
  width?: number
  height?: number
  alt: Record<string, string>
  hash: string
  version: number
  created_at: string
  updated_at: string
  created_by: string
  updated_by: string
}

export type MediaList = { media: Medium[]; total: number }

// Which media a list shows: all, only images, or only the other files.
export type MediaKind = '' | 'image' | 'file'
