import { describe, expect, it } from 'vitest'
import type { PanelModule } from '../modules/types.ts'
import { modules } from '../modules/registry.ts'
import { parseRoute } from '../shared/routing/index.ts'
import { moduleFor, modulesFor, navRows } from './modules.ts'

const page = () => Promise.resolve(() => null)
const icon = () => null
const entries: PanelModule = { id: 'entries', label: 'Entries', basePath: '/entries', icon, page }
const people: PanelModule = { id: 'people', label: 'People', basePath: '/people', icon, adminOnly: true, page }
const activity: PanelModule = { id: 'activity', label: 'Activity', basePath: '/activity', icon, allSitesOnly: true, page }

describe('moduleFor', () => {
  it('finds the module of the first segment and passes the rest on', () => {
    expect(moduleFor([entries, people], ['entries', 'about'])).toEqual({ module: entries, rest: ['about'] })
  })

  it('finds nothing for unknown addresses', () => {
    expect(moduleFor([entries, people], ['sites'])).toBeNull()
    expect(moduleFor([entries, people], [])).toBeNull()
  })
})

describe('registry', () => {
  it('gives every module its own address', () => {
    const paths = modules.map((module) => module.basePath)
    expect(new Set(paths).size).toBe(paths.length)
  })
})

describe('modulesFor', () => {
  it('leaves the areas only for administrators out for editors', () => {
    expect(modulesFor([entries, people], { role: 'admin', all_sites: true })).toEqual([entries, people])
    expect(modulesFor([entries, people], { role: 'editor', all_sites: true })).toEqual([entries])
  })

  it('leaves the areas of the whole instance to administrators of all sites', () => {
    expect(modulesFor([entries, activity], { role: 'admin', all_sites: true })).toEqual([entries, activity])
    expect(modulesFor([entries, activity], { role: 'admin', all_sites: false })).toEqual([entries])
    expect(modulesFor([entries, activity], { role: 'editor', all_sites: true })).toEqual([entries])
  })
})

describe('navRows', () => {
  it('starts with the start page and marks the current area', () => {
    const rows = navRows([entries])
    expect(rows.map((row) => row.key)).toEqual(['start', 'entries'])
    expect(rows[0].isCurrent(parseRoute('#/'))).toBe(true)
    expect(rows[1].isCurrent(parseRoute('#/entries/about'))).toBe(true)
    expect(rows[1].href).toBe('#/entries')
  })

  it('leaves out areas without an entry in the sidebar', () => {
    const account: PanelModule = { id: 'account', label: 'Your account', basePath: '/account', icon, page, hidden: true }
    expect(navRows([entries, account]).map((row) => row.key)).toEqual(['start', 'entries'])
  })

  it("marks the list of sites only on its own address, not on a site's pages", () => {
    const sites: PanelModule = { id: 'sites', label: 'Sites', basePath: '/sites', icon, page }
    const rows = navRows([sites])
    expect(rows[1].isCurrent(parseRoute('#/sites'))).toBe(true)
    expect(rows[1].isCurrent(parseRoute('#/sites/blog'))).toBe(false)
  })
})
