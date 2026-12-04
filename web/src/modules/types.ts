import type { ComponentType } from 'react'
import type { Route } from '../shared/routing/index.ts'

export type ModuleProps = {
  segments: string[]
}

// A row in the sidebar: the start page or an area.
export type NavRow = {
  key: string
  label: string
  href: string
  icon: ComponentType
  isCurrent: (route: Route) => boolean
}

export type PanelModule = {
  id: string
  // The area's name from AREA (src/shared/areas): sidebar entry and page title.
  label: string
  basePath: string
  icon: ComponentType
  // Only for administrators: an editor neither sees nor opens it.
  adminOnly?: boolean
  // Only for administrators of all sites (it concerns the whole instance, like the activity log).
  allSitesOnly?: boolean
  // Opened from elsewhere (the account menu), with no entry in the sidebar.
  hidden?: boolean
  // Loads the page on demand, so its code stays out of the first download:
  // `() => import('./TokensPage.tsx').then((page) => page.TokensPage)`.
  page: () => Promise<ComponentType<ModuleProps>>
}
