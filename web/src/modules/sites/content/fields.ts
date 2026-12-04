import type { BlockType, Field, FieldKind, Schema } from './types.ts'

// The kinds of fields in plain words, in the order they are offered, and the same rules as the server
// (internal/schema/schema.go), so the editor says what is wrong before saving.

export const KINDS: { kind: FieldKind; label: string; hint: string }[] = [
  { kind: 'text', label: 'Short text', hint: 'A title, a name, a line or a few.' },
  { kind: 'markdown', label: 'Formatted text', hint: 'Running text with headings, lists, links and emphasis.' },
  { kind: 'number', label: 'Number', hint: 'A price, a count, a rating.' },
  { kind: 'boolean', label: 'Yes/no', hint: 'Something that is on or off.' },
  { kind: 'date', label: 'Date', hint: 'A day, or a day and a time.' },
  { kind: 'choice', label: 'Choice', hint: 'One (or several) of values you set here.' },
  { kind: 'reference', label: 'Link to another entry', hint: 'An author, related posts, a category entry.' },
  { kind: 'medium', label: 'Image or file', hint: 'A picture or a download.' },
  { kind: 'list', label: 'List of words', hint: 'Tags or keywords.' },
  { kind: 'blocks', label: 'Blocks', hint: 'Parts of a page in any order, such as a hero or a call to action.' },
]

export function kindLabel(kind: string): string {
  return KINDS.find((candidate) => candidate.kind === kind)?.label ?? kind
}

// Short names the server keeps for itself; fields can't use them.
export const RESERVED_KEYS = [
  'id',
  'key',
  'slug',
  'type',
  'status',
  'state',
  'language',
  'languages',
  'version',
  'created_at',
  'updated_at',
  'published_at',
  'fields',
  'site',
]

const KEY_RE = /^[a-z][a-z0-9_]{0,62}$/

const REPLACE: Record<string, string> = {
  ä: 'ae', ö: 'oe', ü: 'ue', ß: 'ss', à: 'a', á: 'a', â: 'a', è: 'e', é: 'e', ê: 'e', ì: 'i', í: 'i', î: 'i',
  ò: 'o', ó: 'o', ô: 'o', ù: 'u', ú: 'u', û: 'u', ç: 'c', ñ: 'n',
}

// A short name made from a label: "Published on" → "published_on", "Größe (cm)" → "groesse_cm". It starts with a
// letter, so "2nd title" → "f_2nd_title"; nothing usable → fallback.
export function keyFromLabel(label: string, fallback = 'field'): string {
  let out = ''
  let underscore = false
  for (const char of label.toLowerCase()) {
    const plain = REPLACE[char] ?? char
    for (const c of plain) {
      if ((c >= 'a' && c <= 'z') || (c >= '0' && c <= '9')) {
        out += c
        underscore = false
      } else if (!underscore && out.length > 0) {
        out += '_'
        underscore = true
      }
    }
  }
  out = out.replace(/^_+|_+$/g, '')
  if (!out) return fallback
  if (!/^[a-z]/.test(out)) out = `f_${out}`
  return out.slice(0, 63).replace(/_+$/, '')
}

// A label from a short name, as the server makes one: "published_on" → "Published on".
export function labelFromKey(key: string): string {
  if (!key) return ''
  return key[0].toUpperCase() + key.slice(1).replace(/_/g, ' ')
}

export function keyProblem(key: string, taken: string[], what = 'field'): string | null {
  if (!key) return `Enter a short name for the ${what}.`
  if (!KEY_RE.test(key)) return 'Start with a lowercase letter, then lowercase letters, digits and underscores (at most 63).'
  if (what === 'field' && RESERVED_KEYS.includes(key)) return 'OwnCMS uses this short name itself; choose another one.'
  if (taken.includes(key)) return `There is a ${what} with this short name already.`
  return null
}

export type Option =
  | 'min_length'
  | 'max_length'
  | 'multiline'
  | 'min'
  | 'max'
  | 'integer'
  | 'with_time'
  | 'choices'
  | 'multiple'
  | 'types'
  | 'min_items'
  | 'max_items'
  | 'allowed_blocks'

// The options that fit a kind (and, for item counts, whether several values are allowed).
export function optionsFor(kind: FieldKind, multiple = false): Option[] {
  const out: Option[] = []
  if (kind === 'text' || kind === 'markdown' || kind === 'list') out.push('min_length', 'max_length')
  if (kind === 'text') out.push('multiline')
  if (kind === 'number') out.push('min', 'max', 'integer')
  if (kind === 'date') out.push('with_time')
  if (kind === 'choice') out.push('choices')
  if (kind === 'choice' || kind === 'reference' || kind === 'medium') out.push('multiple')
  if (kind === 'reference') out.push('types')
  if (kind === 'list' || kind === 'blocks' || multiple) out.push('min_items', 'max_items')
  if (kind === 'blocks') out.push('allowed_blocks')
  return out
}

const ALL_OPTIONS: Option[] = [
  'min_length',
  'max_length',
  'multiline',
  'min',
  'max',
  'integer',
  'with_time',
  'choices',
  'multiple',
  'types',
  'min_items',
  'max_items',
  'allowed_blocks',
]

// A field as it is sent: options that don't fit its kind and empty ones left out, so a change of kind
// doesn't leave options behind that the server would refuse.
export function cleanField(field: Field, inBlock = false): Field {
  const fits = optionsFor(field.kind, field.multiple === true)
  const out: Field = { key: field.key, kind: field.kind }
  if (field.label?.trim()) out.label = field.label.trim()
  if (field.help?.trim()) out.help = field.help.trim()
  if (field.required) out.required = true
  if (field.translatable && !inBlock) out.translatable = true
  for (const option of ALL_OPTIONS) {
    if (!fits.includes(option)) continue
    const value = field[option]
    if (value === undefined || value === null || value === false) continue
    if (Array.isArray(value) && value.length === 0) continue
    if (option === 'choices') {
      out.choices = (value as Field['choices'])!
        .map((choice) => ({ value: choice.value.trim(), label: choice.label?.trim() || undefined }))
        .filter((choice) => choice.value)
      continue
    }
    ;(out as Record<string, unknown>)[option] = value
  }
  return out
}

// What is wrong with one field, as the server would say it, or null.
export function fieldProblem(field: Field, siblings: string[], blockKeys: string[], inBlock: boolean): string | null {
  const key = keyProblem(field.key, siblings)
  if (key) return key
  if (inBlock && field.kind === 'blocks') return 'Blocks cannot hold blocks.'
  const range = (lo: number | undefined, hi: number | undefined, what: string) =>
    lo !== undefined && hi !== undefined && lo > hi ? `The smallest ${what} is larger than the largest.` : null
  const lengths = range(field.min_length, field.max_length, 'length')
  if (lengths) return lengths
  const numbers = range(field.min, field.max, 'number')
  if (numbers) return numbers
  const items = range(field.min_items, field.max_items, 'count')
  if (items) return items
  if (field.kind === 'choice') {
    const values = (field.choices ?? []).map((choice) => choice.value.trim()).filter(Boolean)
    if (values.length === 0) return 'Add at least one value to choose from.'
    if (new Set(values).size !== values.length) return 'A value to choose from is there twice.'
  }
  if (field.kind === 'blocks') {
    const allowed = field.allowed_blocks ?? []
    if (allowed.length === 0) return 'Allow at least one block type.'
    const missing = allowed.find((key) => !blockKeys.includes(key))
    if (missing) return `There is no block type ${missing} (any more).`
  }
  return null
}

// What is wrong with a whole schema before saving, or null. The server checks again.
export function schemaProblem(schema: Schema): string | null {
  if (schema.fields.length === 0) return 'Add at least one field.'
  const blocks = schema.blocks ?? []
  const blockKeys = blocks.map((block) => block.key)
  for (const [index, field] of schema.fields.entries()) {
    const others = schema.fields.filter((_, i) => i !== index).map((other) => other.key)
    const problem = fieldProblem(field, others, blockKeys, false)
    if (problem) return `${field.label || field.key || 'A field'}: ${problem}`
  }
  for (const [index, block] of blocks.entries()) {
    const others = blocks.filter((_, i) => i !== index).map((other) => other.key)
    const key = keyProblem(block.key, others, 'block type')
    if (key) return `${block.label || 'A block type'}: ${key}`
    if (block.fields.length === 0) return `${block.label || block.key}: add at least one field.`
    for (const [i, field] of block.fields.entries()) {
      const siblings = block.fields.filter((_, j) => j !== i).map((other) => other.key)
      const problem = fieldProblem(field, siblings, [], true)
      if (problem) return `${block.label || block.key}, ${field.label || field.key}: ${problem}`
    }
    if (!schema.fields.some((field) => field.allowed_blocks?.includes(block.key))) {
      return `${block.label || block.key} is not allowed in any blocks field; allow it in one or remove it.`
    }
  }
  return null
}

// The schema as it is sent.
export function cleanSchema(schema: Schema): Schema {
  const out: Schema = { fields: schema.fields.map((field) => cleanField(field)) }
  const blocks = (schema.blocks ?? []).map(
    (block): BlockType => ({
      key: block.key,
      label: block.label?.trim() || undefined,
      help: block.help?.trim() || undefined,
      fields: block.fields.map((field) => cleanField(field, true)),
    }),
  )
  if (blocks.length > 0) out.blocks = blocks
  return out
}

// Moves the item at index by delta (−1 up, +1 down) and returns a new list.
export function move<T>(list: T[], index: number, delta: number): T[] {
  const to = index + delta
  if (to < 0 || to >= list.length) return list
  const out = [...list]
  const [item] = out.splice(index, 1)
  out.splice(to, 0, item)
  return out
}

// A short description of a field's settings, for the list of fields: "Required · In each language · Up to 120
// characters".
export function fieldSummary(field: Field): string {
  const parts: string[] = [kindLabel(field.kind)]
  if (field.required) parts.push('Required')
  if (field.translatable) parts.push('In each language')
  if (field.multiple) parts.push('Several allowed')
  if (field.max_length !== undefined && field.kind !== 'list') parts.push(`Up to ${field.max_length} characters`)
  const count = (n: number, one: string, many: string) => `${n} ${n === 1 ? one : many}`
  if (field.kind === 'choice') parts.push(count(field.choices?.length ?? 0, 'value', 'values'))
  if (field.kind === 'blocks') parts.push(count(field.allowed_blocks?.length ?? 0, 'block type', 'block types'))
  return parts.join(' · ')
}

// The server names fields by their short names ('field "category" (de)'); people know them by their labels:
// 'Category (German)'. languageName turns a language code into its name.
export function withLabels(message: string, fields: Field[], languageName: (tag: string) => string): string {
  return message.replace(/[Ff]ield "([a-z][a-z0-9_]*)"(?: \(([A-Za-z0-9-]+)\))?/g, (_, key: string, lang?: string) => {
    const field = fields.find((candidate) => candidate.key === key)
    const name = field ? field.label || labelFromKey(key) : labelFromKey(key)
    return lang ? `${name} (${languageName(lang)})` : name
  })
}
