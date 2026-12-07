import { AREA } from '../../shared/areas/index.ts'
import { UpdateIcon } from '../../shared/ui/index.ts'
import type { PanelModule } from '../types.ts'

// New versions of OwnCMS and installing them: administrators of all sites only (the server refuses everyone
// else, and access tokens).
export const updatesModule: PanelModule = {
  id: 'updates',
  label: AREA.updates,
  basePath: '/updates',
  icon: UpdateIcon,
  allSitesOnly: true,
  page: () => import('./UpdatesPage.tsx').then((page) => page.UpdatesPage),
}
