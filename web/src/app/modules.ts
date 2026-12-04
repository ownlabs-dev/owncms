import type { NavRow, PanelModule } from '../modules/types.ts'
import { hrefFor } from '../shared/routing/index.ts'
import type { User } from '../shared/session/index.ts'
import { OverviewIcon } from '../shared/ui/index.ts'

// The areas the person may open: editors get none of those only for administrators.
export function modulesFor(modules: PanelModule[], user: Pick<User, 'role'>): PanelModule[] {
  return user.role === 'admin' ? modules : modules.filter((module) => !module.adminOnly)
}

export function moduleFor(
  modules: PanelModule[],
  segments: string[],
): { module: PanelModule; rest: string[] } | null {
  const [first, ...rest] = segments
  const module = modules.find((candidate) => candidate.basePath.replace(/^\//, '') === first)
  return module ? { module, rest } : null
}

// The sidebar's rows: the start page, then every area the person may open.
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
    ...shown.map((module) => {
      const path = module.basePath.replace(/^\//, '')
      return {
        key: module.id,
        label: module.label,
        href: hrefFor(path),
        icon: module.icon,
        isCurrent: (route: { segments: string[] }) => route.segments[0] === path,
      }
    }),
  ]
}
