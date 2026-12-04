import type { NavRow, PanelModule } from '../modules/types.ts'
import { hrefFor } from '../shared/routing/index.ts'
import type { User } from '../shared/session/index.ts'
import { OverviewIcon } from '../shared/ui/index.ts'

// The areas the person may open: editors get none of those only for administrators, and administrators of
// some sites none of those for the whole instance.
export function modulesFor(modules: PanelModule[], user: Pick<User, 'role' | 'all_sites'>): PanelModule[] {
  return modules.filter((module) => {
    if (module.adminOnly && user.role !== 'admin') return false
    if (module.allSitesOnly && (user.role !== 'admin' || !user.all_sites)) return false
    return true
  })
}

export function moduleFor(
  modules: PanelModule[],
  segments: string[],
): { module: PanelModule; rest: string[] } | null {
  const [first, ...rest] = segments
  const module = modules.find((candidate) => candidate.basePath.replace(/^\//, '') === first)
  return module ? { module, rest } : null
}

// The column of "All sites": the start page, then every area the person may open. The list of sites
// is current only on its own address: a site's pages belong to its tile.
export function navRows(shown: PanelModule[]): NavRow[] {
  const start: NavRow = {
    key: 'start',
    label: 'Start',
    href: hrefFor(),
    icon: OverviewIcon,
    isCurrent: (route) => route.segments.length === 0,
  }
  return [
    start,
    ...shown
      .filter((module) => !module.hidden)
      .map((module) => {
        const path = module.basePath.replace(/^\//, '')
        return {
          key: module.id,
          label: module.label,
          href: hrefFor(path),
          icon: module.icon,
          isCurrent: (route: { segments: string[] }) =>
            route.segments[0] === path && (path !== 'sites' || route.segments.length === 1),
        }
      }),
  ]
}
