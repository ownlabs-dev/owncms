import type { NavRow } from '../../modules/types.ts'
import { siteHref, siteKeyFromSegments } from '../../modules/sites/index.ts'
import type { Route } from '../../shared/routing/index.ts'
import { OverviewIcon, SettingsIcon } from '../../shared/ui/index.ts'

// The rail's first tile: all sites, with the start page and the areas. Every other tile is a site.
export const ALL = 'all'

// Which rail tile a route belongs to: a site's pages name their site, everything else is "All sites".
// A site that isn't (or no longer) in the list falls back to "All sites".
export function selectTile(route: Route, siteKeys: string[]): string {
  const key = siteKeyFromSegments(route.segments)
  return key && siteKeys.includes(key) ? key : ALL
}

// The column of a site: its overview, and its settings for administrators.
export function siteRows(key: string, admin: boolean): NavRow[] {
  const rows: NavRow[] = [
    {
      key: `site:${key}:overview`,
      label: 'Overview',
      href: siteHref(key),
      icon: OverviewIcon,
      isCurrent: (route) => siteKeyFromSegments(route.segments) === key && route.segments.length === 2,
    },
  ]
  if (admin) {
    rows.push({
      key: `site:${key}:settings`,
      label: 'Settings',
      href: siteHref(key, 'settings'),
      icon: SettingsIcon,
      isCurrent: (route) => siteKeyFromSegments(route.segments) === key && route.segments[2] === 'settings',
    })
  }
  return rows
}

export function currentRow(rows: NavRow[], route: Route): string | null {
  return rows.find((row) => row.isCurrent(route))?.key ?? null
}

// Two letters of a person's address, "anna.berg@…" → "AB".
export function accountInitials(email: string): string {
  const name = email.split('@')[0] ?? ''
  const parts = name.split(/[._-]+/).filter(Boolean)
  const letters = parts.length >= 2 ? parts[0][0] + parts[1][0] : name.slice(0, 2)
  return letters.toUpperCase() || '?'
}
