import { describe, expect, it } from 'vitest'
import { parseRoute } from '../../shared/routing/index.ts'
import { accountInitials, ALL, currentRow, selectTile, siteRows } from './selection.ts'

describe('selectTile', () => {
  it("selects a site on its own pages and All sites everywhere else", () => {
    const keys = ['blog', 'shop']
    expect(selectTile(parseRoute('#/sites/blog'), keys)).toBe('blog')
    expect(selectTile(parseRoute('#/sites/Shop/settings'), keys)).toBe('shop')
    expect(selectTile(parseRoute('#/sites'), keys)).toBe(ALL)
    expect(selectTile(parseRoute('#/tokens'), keys)).toBe(ALL)
    expect(selectTile(parseRoute('#/'), keys)).toBe(ALL)
    expect(selectTile(parseRoute('#/sites/gone'), keys)).toBe(ALL)
  })
})

describe('siteRows', () => {
  it('lists the settings only for administrators and marks the open page', () => {
    expect(siteRows('blog', false).map((row) => row.label)).toEqual(['Overview', 'Search', 'Images and files'])
    const rows = siteRows('blog', true)
    expect(rows.map((row) => row.href)).toEqual(['#/sites/blog', '#/sites/blog/search', '#/sites/blog/media', '#/sites/blog/types', '#/sites/blog/settings'])
    expect(currentRow(rows, parseRoute('#/sites/blog/media/abc'))).toBe('site:blog:media')
    expect(currentRow(rows, parseRoute('#/sites/blog'))).toBe('site:blog:overview')
    expect(currentRow(rows, parseRoute('#/sites/blog/settings'))).toBe('site:blog:settings')
    expect(currentRow(rows, parseRoute('#/sites/shop'))).toBeNull()
  })

  it('lists a row per content type, current on its entries and their pages', () => {
    const rows = siteRows('blog', false, [{ key: 'post', name: 'Blog post' }])
    expect(rows.map((row) => row.label)).toEqual(['Overview', 'Search', 'Blog post', 'Images and files'])
    expect(currentRow(rows, parseRoute('#/sites/blog/content/post'))).toBe('site:blog:content:post')
    expect(currentRow(rows, parseRoute('#/sites/blog/content/post/abc/history'))).toBe('site:blog:content:post')
    const admin = siteRows('blog', true, [{ key: 'post', name: 'Blog post' }])
    expect(currentRow(admin, parseRoute('#/sites/blog/types/post'))).toBe('site:blog:types')
  })
})

describe('accountInitials', () => {
  it('takes two letters of the address', () => {
    expect(accountInitials('anna.berg@example.com')).toBe('AB')
    expect(accountInitials('ada@example.com')).toBe('AD')
  })
})
