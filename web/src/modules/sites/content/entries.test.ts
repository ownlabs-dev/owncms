import { describe, expect, it } from 'vitest'
import {
  actionLabel,
  addWords,
  describeBy,
  emptyLanguages,
  fromLocalInput,
  groupDiff,
  missingForPublishing,
  parseProblems,
  showValue,
  statusLabel,
  toLocalInput,
  withValue,
} from './entries.ts'
import type { Schema } from './types.ts'

const schema: Schema = {
  fields: [
    { key: 'title', kind: 'text', required: true, translatable: true },
    { key: 'price', kind: 'number', required: true },
    { key: 'body', kind: 'markdown', translatable: true },
  ],
}

describe('entries in words', () => {
  it('names statuses and actions', () => {
    expect(statusLabel('changed')).toBe('Changed since publishing')
    expect(statusLabel('deleted')).toBe('In the bin')
    expect(actionLabel('revert')).toBe('Went back to an earlier version')
    expect(actionLabel('fit')).toBe('Fitted to changed fields')
  })
  it('says which program made a change', () => {
    expect(describeBy('ada@example.com via token Claude')).toBe('ada@example.com through Claude')
    expect(describeBy('ada@example.com')).toBe('ada@example.com')
  })
})

describe('values', () => {
  it('set one language and keep the others', () => {
    const values = withValue({ title: { de: 'Hallo' } }, schema.fields[0], 'en', 'Hello')
    expect(values).toEqual({ title: { de: 'Hallo', en: 'Hello' } })
    expect(withValue(values, schema.fields[1], 'en', 3)).toEqual({ title: { de: 'Hallo', en: 'Hello' }, price: 3 })
  })
  it('find what is missing for publishing and empty languages', () => {
    expect(missingForPublishing(schema, { title: { en: 'Hello' } }, 'de').map((f) => f.key)).toEqual(['title', 'price'])
    expect(emptyLanguages(schema, { title: { de: 'Hallo' } }, ['de', 'en'])).toEqual(['en'])
  })
  it('add words without doubles', () => {
    expect(addWords(['a'], ' b, a ,c,')).toEqual(['a', 'b', 'c'])
  })
  it('converts dates with time for the browser and back', () => {
    const iso = '2026-12-04T09:30:00Z'
    expect(fromLocalInput(toLocalInput(iso))).toBe(iso)
    expect(fromLocalInput('')).toBe('')
  })
})

describe('server problems', () => {
  it('go to their field and language', () => {
    expect(parseProblems('field "title" (de) needs a value; field "price" must be a number; there is no field "x"')).toEqual([
      { field: 'title', language: 'de', text: 'Field "title" (de) needs a value' },
      { field: 'price', language: null, text: 'Field "price" must be a number' },
      { field: null, language: null, text: 'There is no field "x"' },
    ])
  })
})

describe('comparisons', () => {
  it('group the languages of a field', () => {
    const groups = groupDiff([
      { field: 'title', label: 'Title', language: 'de', change: 'changed' },
      { field: 'title', label: 'Title', language: 'en', change: 'added' },
      { field: 'price', label: 'Price', change: 'removed' },
    ])
    expect(groups.map((g) => [g.field, g.changes.length])).toEqual([
      ['title', 2],
      ['price', 1],
    ])
  })
  it('show values in words', () => {
    expect(showValue(true)).toBe('Yes')
    expect(showValue(['a', 'b'])).toBe('a, b')
    expect(showValue([{ type: 'hero', fields: {} }])).toBe('1 block: hero')
    expect(showValue(undefined)).toBe('—')
  })
})
