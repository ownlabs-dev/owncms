import type { EntryStatus, Field, FieldDiff, Schema, Values } from './types.ts'

// How entries, their changes and their history are told in words.

export const STATUS: Record<EntryStatus, { label: string; tone: 'positive' | 'neutral' | 'warning' }> = {
  draft: { label: 'Draft', tone: 'neutral' },
  published: { label: 'Published', tone: 'positive' },
  changed: { label: 'Changed since publishing', tone: 'warning' },
  archived: { label: 'Archived', tone: 'neutral' },
  deleted: { label: 'In the bin', tone: 'neutral' },
}

export function statusLabel(status: string): string {
  return STATUS[status as EntryStatus]?.label ?? status
}

// The server names a change made with an access token "<person> via token <name>": say which assistant or
// program it was in words, as the activity log does.
const VIA_TOKEN = ' via token '

export function describeBy(by: string): string {
  if (!by) return 'Someone'
  if (by === 'system') return 'OwnCMS'
  const at = by.indexOf(VIA_TOKEN)
  if (at < 0) return by
  return `${by.slice(0, at)} through ${by.slice(at + VIA_TOKEN.length)}`
}

// What a revision did, in words.
export const ACTION: Record<string, string> = {
  create: 'Written',
  'create-publish': 'Written and published',
  update: 'Changed',
  publish: 'Published',
  unpublish: 'Taken offline',
  archive: 'Archived',
  unarchive: 'Taken out of the archive',
  delete: 'Moved to the bin',
  restore: 'Restored from the bin',
  revert: 'Went back to an earlier version',
  fit: 'Fitted to changed fields',
}

export function actionLabel(action: string): string {
  return ACTION[action] ?? 'Changed'
}

// The status filters of a list of entries: the address's ?status= and the server's.
export const FILTERS: { id: string; label: string }[] = [
  { id: '', label: 'Current' },
  { id: 'published', label: 'Published' },
  { id: 'archived', label: 'Archived' },
  { id: 'deleted', label: 'Bin' },
]

// A value counts as empty like on the server: nothing, blank text, an empty list or object.
export function isEmpty(value: unknown): boolean {
  if (value === undefined || value === null) return true
  if (typeof value === 'string') return value.trim() === ''
  if (Array.isArray(value)) return value.length === 0
  if (typeof value === 'object') return Object.keys(value as object).length === 0
  return false
}

// The value of a field in a language (translatable fields hold one value per language).
export function valueOf(values: Values, field: Field, language: string): unknown {
  const value = values[field.key]
  if (!field.translatable) return value
  if (value && typeof value === 'object' && !Array.isArray(value)) return (value as Record<string, unknown>)[language]
  return undefined
}

// Sets the value of a field (in a language), leaving the other languages as they are.
export function withValue(values: Values, field: Field, language: string, value: unknown): Values {
  if (!field.translatable) return { ...values, [field.key]: value }
  const current = values[field.key]
  const perLanguage = current && typeof current === 'object' && !Array.isArray(current) ? { ...(current as Record<string, unknown>) } : {}
  perLanguage[language] = value
  return { ...values, [field.key]: perLanguage }
}

// The languages in which a required translatable field is still empty, for marking the language switch.
// Only the default language is needed for publishing; the others are shown as empty, not as missing.
export function emptyLanguages(schema: Schema, values: Values, languages: string[]): string[] {
  return languages.filter((language) =>
    schema.fields.some((field) => field.required && field.translatable && isEmpty(valueOf(values, field, language))),
  )
}

// Required fields still empty for publishing: in the default language when translatable.
export function missingForPublishing(schema: Schema, values: Values, defaultLanguage: string): Field[] {
  return schema.fields.filter((field) => field.required && isEmpty(valueOf(values, field, defaultLanguage)))
}

export type Problem = { field: string | null; language: string | null; text: string }

// The server's problems with values ("field \"title\" (de) needs a value; field \"price\" must be a number")
// split up and given to their field and language, so the form shows them next to the field.
export function parseProblems(message: string): Problem[] {
  return message
    .split('; ')
    .map((part) => part.trim())
    .filter(Boolean)
    .map((part) => {
      const match = /^[Ff]ield "([a-z][a-z0-9_]*)"(?: \(([A-Za-z0-9-]+)\))?/.exec(part)
      return { field: match?.[1] ?? null, language: match?.[2] ?? null, text: capitalize(part) }
    })
}

function capitalize(text: string): string {
  return text ? text[0].toUpperCase() + text.slice(1) : text
}

// A diff grouped by field, the languages of a translatable field together, in the order the server sends.
export function groupDiff(fields: FieldDiff[]): { field: string; label: string; changes: FieldDiff[] }[] {
  const groups: { field: string; label: string; changes: FieldDiff[] }[] = []
  for (const change of fields) {
    const group = groups.find((candidate) => candidate.field === change.field)
    if (group) group.changes.push(change)
    else groups.push({ field: change.field, label: change.label || change.field, changes: [change] })
  }
  return groups
}

// A value shown in a comparison or a list: texts as they are, lists joined, blocks counted.
export function showValue(value: unknown): string {
  if (value === undefined || value === null || value === '') return '—'
  if (typeof value === 'boolean') return value ? 'Yes' : 'No'
  if (typeof value === 'number') return String(value)
  if (typeof value === 'string') return value
  if (Array.isArray(value)) {
    if (value.length > 0 && value.every((item) => item && typeof item === 'object' && 'type' in item)) {
      const types = value.map((item) => String((item as { type: unknown }).type))
      return `${value.length} ${value.length === 1 ? 'block' : 'blocks'}: ${types.join(', ')}`
    }
    return value.map((item) => showValue(item)).join(', ')
  }
  return JSON.stringify(value)
}

// What the change of a field was, in words.
export function changeLabel(change: FieldDiff['change']): string {
  return change === 'added' ? 'Added' : change === 'removed' ? 'Removed' : 'Changed'
}

// A date-and-time field holds "2026-12-04T09:00:00Z"; the browser's input wants local "2026-12-04T10:00".
export function toLocalInput(value: string): string {
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return ''
  const pad = (n: number) => String(n).padStart(2, '0')
  return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())}T${pad(date.getHours())}:${pad(date.getMinutes())}`
}

export function fromLocalInput(value: string): string {
  if (!value) return ''
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return ''
  return date.toISOString().replace(/\.\d{3}Z$/, 'Z')
}

// Adds words to a list of words: split at commas, trimmed, without doubles.
export function addWords(list: string[], input: string): string[] {
  const out = [...list]
  for (const word of input.split(',').map((part) => part.trim())) {
    if (word && !out.includes(word)) out.push(word)
  }
  return out
}
