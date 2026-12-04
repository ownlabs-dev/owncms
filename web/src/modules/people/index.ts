import { PeopleIcon } from '../../shared/ui/index.ts'
import { AREA } from '../../shared/areas/index.ts'
import type { PanelModule } from '../types.ts'

// Everyone who can sign in: managed by administrators of all sites only.
export const peopleModule: PanelModule = {
  id: 'people',
  label: AREA.people,
  basePath: '/people',
  icon: PeopleIcon,
  allSitesOnly: true,
  page: () => import('./PeoplePage.tsx').then((page) => page.PeoplePage),
}
