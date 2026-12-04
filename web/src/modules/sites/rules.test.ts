import { describe, expect, it } from 'vitest'
import {
  addLanguage,
  contentAddress,
  keyKindLabel,
  keyNameProblem,
  overviewAddress,
  keyFromName,
  keyProblem,
  languageName,
  nameProblem,
  normalizeLanguage,
  removeLanguage,
  siteHue,
  siteInitials,
  siteKeyFromSegments,
} from './rules.ts'

describe('keyFromName', () => {
  it('makes the same short name as the server', () => {
    expect(keyFromName('Mein Blög!')).toBe('mein-bloeg')
    expect(keyFromName('  Hello   World ')).toBe('hello-world')
    expect(keyFromName('Café 2026')).toBe('cafe-2026')
    expect(keyFromName('!!!')).toBe('site')
    expect(keyFromName('a'.repeat(70))).toHaveLength(63)
  })
})

describe('keyProblem and nameProblem', () => {
  it('accept good values and explain bad ones', () => {
    expect(keyProblem('shop-2')).toBeNull()
    expect(keyProblem('Shop')).toBeNull()
    expect(keyProblem('-shop')).toMatch(/hyphen/)
    expect(keyProblem('')).toMatch(/short name/)
    expect(nameProblem(' Blog ')).toBeNull()
    expect(nameProblem('  ')).toMatch(/name/)
    expect(nameProblem('x'.repeat(101))).toMatch(/100/)
  })
})

describe('languages', () => {
  it('writes codes the usual way', () => {
    expect(normalizeLanguage('EN')).toBe('en')
    expect(normalizeLanguage('de_ch')).toBe('de-CH')
    expect(normalizeLanguage('zh-hant-tw')).toBe('zh-Hant-TW')
    expect(normalizeLanguage('english')).toBeNull()
  })

  it('names languages, falling back to the code', () => {
    expect(languageName('de', 'en')).toBe('German')
    expect(languageName('qqq', 'en')).toBe('qqq')
  })

  it('adds each language once', () => {
    expect(addLanguage(['en'], 'DE')).toEqual({ languages: ['en', 'de'] })
    expect(addLanguage(['en'], 'en')).toHaveProperty('problem')
    expect(addLanguage(['en'], 'english')).toHaveProperty('problem')
  })

  it('moves the default language when it is removed', () => {
    expect(removeLanguage(['de', 'en'], 'de', 'de')).toEqual({ languages: ['en'], defaultLanguage: 'en' })
    expect(removeLanguage(['de', 'en'], 'de', 'en')).toEqual({ languages: ['de'], defaultLanguage: 'de' })
  })
})

describe('tiles', () => {
  it('takes two letters of the name', () => {
    expect(siteInitials('Company blog')).toBe('CB')
    expect(siteInitials('shop')).toBe('Sh')
    expect(siteInitials('Ölmühle')).toBe('Öl')
    expect(siteInitials('!!')).toBe('?')
  })

  it('keeps a colour per site', () => {
    expect(siteHue('abc')).toBe(siteHue('abc'))
    expect(siteHue('abc')).toBeGreaterThanOrEqual(0)
    expect(siteHue('abc')).toBeLessThan(6)
  })

  it('reads the site of a page from its address', () => {
    expect(siteKeyFromSegments(['sites', 'Blog', 'settings'])).toBe('blog')
    expect(siteKeyFromSegments(['sites'])).toBeNull()
    expect(siteKeyFromSegments(['tokens'])).toBeNull()
  })
})

describe('website keys', () => {
  it('shows where the content is read', () => {
    expect(contentAddress('https://cms.example.com/', 'blog')).toBe('https://cms.example.com/content/blog')
    expect(overviewAddress('https://cms.example.com', 'blog')).toBe('https://cms.example.com/content/blog/llms.txt')
  })

  it('names the kinds of keys', () => {
    expect(keyKindLabel('read')).toBe('Reads what is published')
    expect(keyKindLabel('preview')).toBe('Also reads drafts, for previews')
  })

  it('checks the name', () => {
    expect(keyNameProblem('  ')).toBe('Enter the name of the website that uses the key.')
    expect(keyNameProblem('x'.repeat(101))).toBe('The name can have at most 100 characters.')
    expect(keyNameProblem('Website')).toBeNull()
  })
})
