import { describe, expect, it } from 'vitest'
import { withLabels, cleanField, cleanSchema, fieldProblem, fieldSummary, keyFromLabel, labelFromKey, move, optionsFor, schemaProblem } from './fields.ts'

describe('keyFromLabel', () => {
  it.each([
    ['Published on', 'published_on'],
    ['Größe (cm)', 'groesse_cm'],
    ['2nd title', 'f_2nd_title'],
    ['!!!', 'field'],
    ['  Title  ', 'title'],
  ])('%s → %s', (label, key) => {
    expect(keyFromLabel(label)).toBe(key)
  })
  it('makes labels from keys like the server', () => {
    expect(labelFromKey('published_on')).toBe('Published on')
  })
})

describe('options', () => {
  it('fit the kind', () => {
    expect(optionsFor('text')).toEqual(['min_length', 'max_length', 'multiline'])
    expect(optionsFor('reference')).toEqual(['multiple', 'types'])
    expect(optionsFor('reference', true)).toEqual(['multiple', 'types', 'min_items', 'max_items'])
    expect(optionsFor('boolean')).toEqual([])
  })

  it('are dropped when the kind changes', () => {
    expect(cleanField({ key: 'price', kind: 'number', max_length: 10, multiline: true, min: 0, required: true })).toEqual({
      key: 'price',
      kind: 'number',
      required: true,
      min: 0,
    })
  })

  it('leave out translatable inside blocks, and empty choices', () => {
    expect(cleanField({ key: 'a', kind: 'choice', translatable: true, choices: [{ value: ' x ' }, { value: '' }] }, true)).toEqual({
      key: 'a',
      kind: 'choice',
      choices: [{ value: 'x', label: undefined }],
    })
  })
})

describe('problems', () => {
  it('names what the server would refuse', () => {
    expect(fieldProblem({ key: 'status', kind: 'text' }, [], [], false)).toMatch(/OwnCMS uses/)
    expect(fieldProblem({ key: 'a', kind: 'text' }, ['a'], [], false)).toMatch(/already/)
    expect(fieldProblem({ key: 'a', kind: 'choice' }, [], [], false)).toMatch(/at least one value/)
    expect(fieldProblem({ key: 'a', kind: 'number', min: 5, max: 1 }, [], [], false)).toMatch(/larger/)
    expect(fieldProblem({ key: 'a', kind: 'blocks', allowed_blocks: ['x'] }, [], [], false)).toMatch(/no block type x/)
    expect(fieldProblem({ key: 'a', kind: 'blocks', allowed_blocks: ['x'] }, [], ['x'], true)).toMatch(/cannot hold blocks/)
    expect(schemaProblem({ fields: [] })).toMatch(/at least one field/)
    expect(
      schemaProblem({ fields: [{ key: 'title', kind: 'text' }], blocks: [{ key: 'hero', fields: [{ key: 'h', kind: 'text' }] }] }),
    ).toMatch(/not allowed in any blocks field/)
    expect(
      schemaProblem({
        fields: [{ key: 'sections', kind: 'blocks', allowed_blocks: ['hero'] }],
        blocks: [{ key: 'hero', fields: [{ key: 'h', kind: 'text' }] }],
      }),
    ).toBeNull()
  })

  it('cleans a whole schema', () => {
    expect(cleanSchema({ fields: [{ key: 't', kind: 'text', label: ' ' }], blocks: [] })).toEqual({ fields: [{ key: 't', kind: 'text' }] })
  })
})

describe('lists of fields', () => {
  it('move up and down', () => {
    expect(move(['a', 'b', 'c'], 2, -1)).toEqual(['a', 'c', 'b'])
    expect(move(['a', 'b'], 0, -1)).toEqual(['a', 'b'])
  })
  it('summarise a field', () => {
    expect(fieldSummary({ key: 't', kind: 'text', required: true, translatable: true, max_length: 120 })).toBe(
      'Short text · Required · In each language · Up to 120 characters',
    )
  })
})

describe('withLabels', () => {
  it('names fields by their labels and languages by their names', () => {
    const fields = [{ key: 'category', label: 'Kategorie', kind: 'choice' as const }]
    expect(withLabels('removes values from 1 entry (field "category", field "title" (de))', fields, (tag) => (tag === 'de' ? 'German' : tag))).toBe(
      'removes values from 1 entry (Kategorie, Title (German))',
    )
    expect(withLabels('Field "category" needs a value', fields, (tag) => tag)).toBe('Kategorie needs a value')
  })
})
