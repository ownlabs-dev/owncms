import { describe, expect, it } from 'vitest'
import { accessProblem, accessText, makePassword, siteNames, toggleSite } from './access.ts'

const sites = [
  { id: 's1', name: 'Blog' },
  { id: 's2', name: 'Shop' },
  { id: 's3', name: 'Docs' },
]

describe('accessText', () => {
  it('names the role and the sites', () => {
    expect(accessText({ role: 'admin', all_sites: true, sites: [] }, sites)).toBe('Administrator of all sites')
    expect(accessText({ role: 'editor', all_sites: false, sites: ['s2', 's1'] }, sites)).toBe('Editor of Blog and Shop')
    expect(accessText({ role: 'editor', all_sites: false, sites: ['s1', 's2', 's3'] }, sites)).toBe('Editor of Blog, Shop and Docs')
  })

  it('says so when their sites are gone', () => {
    expect(accessText({ role: 'editor', all_sites: false, sites: ['gone'] }, sites)).toBe('Editor, no site at the moment')
  })
})

describe('access choice', () => {
  it('needs a site unless it is all of them', () => {
    expect(accessProblem({ role: 'editor', all_sites: false, sites: [] })).toMatch(/at least one site/)
    expect(accessProblem({ role: 'editor', all_sites: true, sites: [] })).toBeNull()
    expect(accessProblem({ role: 'editor', all_sites: false, sites: ['s1'] })).toBeNull()
  })

  it('ticks and unticks sites', () => {
    expect(toggleSite(['s1'], 's2', true)).toEqual(['s1', 's2'])
    expect(toggleSite(['s1', 's2'], 's1', false)).toEqual(['s2'])
    expect(toggleSite(['s1'], 's1', true)).toEqual(['s1'])
    expect(siteNames(['s3', 'x'], sites)).toEqual(['Docs'])
  })
})

describe('makePassword', () => {
  it('makes four groups of four easily told apart characters', () => {
    const password = makePassword()
    expect(password).toMatch(/^[a-km-zA-HJ-NP-Z2-9]{4}(-[a-km-zA-HJ-NP-Z2-9]{4}){3}$/)
    expect(password).not.toMatch(/[01lIO]/)
    expect(makePassword()).not.toBe(password)
  })

  it('skips bytes that would make some characters likelier', () => {
    // 55 characters: 250 and above are skipped, 0 is "a".
    const bytes = (out: Uint8Array) => out.fill(0).map((_, i) => (i % 2 ? 250 : 0))
    expect(makePassword(bytes)).toBe('aaaa-aaaa-aaaa-aaaa')
  })
})
