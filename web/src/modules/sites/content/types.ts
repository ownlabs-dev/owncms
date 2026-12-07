// The content of a site as the server sends it (internal/control/types.go, entries.go, revisions.go and
// internal/schema).

export type FieldKind =
  | 'text'
  | 'markdown'
  | 'number'
  | 'boolean'
  | 'date'
  | 'choice'
  | 'reference'
  | 'medium'
  | 'list'
  | 'blocks'

export type ChoiceOption = { value: string; label?: string }

// One field of a content type or block type. Which options apply depends on the kind.
export type Field = {
  key: string
  label?: string
  kind: FieldKind
  help?: string
  required?: boolean
  translatable?: boolean
  min_length?: number
  max_length?: number
  multiline?: boolean
  min?: number
  max?: number
  integer?: boolean
  with_time?: boolean
  choices?: ChoiceOption[]
  multiple?: boolean
  types?: string[]
  min_items?: number
  max_items?: number
  allowed_blocks?: string[]
}

export type BlockType = { key: string; label?: string; help?: string; fields: Field[] }

export type Schema = { fields: Field[]; blocks?: BlockType[] }

export type ContentType = {
  id: string
  site: string
  key: string
  name: string
  description: string
  schema: Schema
  version: number
  created_at: string
  updated_at: string
}

export type Values = Record<string, unknown>

export type EntryStatus = 'draft' | 'published' | 'changed' | 'archived' | 'deleted'

export type Entry = {
  id: string
  site: string
  type: string
  slug: string
  title: string
  status: EntryStatus
  values: Values
  published: Values | null
  version: number
  created_at: string
  updated_at: string
  published_at: string | null
  created_by: string
  updated_by: string
  deleted_at?: string
}

export type EntryList = { entries: Entry[]; total: number }

// An entry found by a search (internal/control/search.go): its title in the language it was found in, and
// the part of its text with the first match.
export type SearchResult = {
  id: string
  type: string
  slug: string
  title: string
  language: string
  snippet: string
  status: EntryStatus
  rank: number
}

export type SearchResults = { results: SearchResult[]; total: number }

export type Revision = {
  number: number
  action: string
  reason: string
  by: string
  at: string
  slug: string
  status: EntryStatus
  values?: Values
  published?: Values | null
}

export type RevisionList = { revisions: Revision[]; total: number }

export type DiffLine = { op: '=' | '-' | '+'; text: string }

export type FieldDiff = {
  field: string
  label: string
  language?: string
  change: 'added' | 'removed' | 'changed'
  before?: unknown
  after?: unknown
  lines?: DiffLine[]
}

export type Diff = { from: number; to: number; slug?: string[]; status?: string[]; fields: FieldDiff[] }
