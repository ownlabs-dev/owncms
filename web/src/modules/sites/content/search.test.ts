import { describe, expect, it } from 'vitest'
import { markMatches, searchWords } from './search.ts'

describe('searchWords', () => {
  it('keeps letters and digits, lowercase and without accents', () => {
    expect(searchWords('  "Café" NEAR(x*) café 2026 ')).toEqual(['cafe', 'near', 'x', '2026'])
    expect(searchWords('*** ""')).toEqual([])
  })
})

describe('markMatches', () => {
  it('marks the words that start with a word of the search', () => {
    expect(markMatches('Tomatoes and Tomaten, not potatoes.', ['tomat'])).toEqual([
      { text: 'Tomatoes', match: true },
      { text: ' and ', match: false },
      { text: 'Tomaten', match: true },
      { text: ', not potatoes.', match: false },
    ])
    expect(markMatches('Im Frühling', ['fruh'])).toEqual([
      { text: 'Im ', match: false },
      { text: 'Frühling', match: true },
    ])
    expect(markMatches('Nothing here', ['x'])).toEqual([{ text: 'Nothing here', match: false }])
  })
})
