import { AREA } from '../../shared/areas/index.ts'
import { DatabaseIcon } from '../../shared/ui/index.ts'
import type { PanelModule } from '../types.ts'

// Where images and files are kept: managed by administrators of all sites only.
export const storageModule: PanelModule = {
  id: 'storage',
  label: AREA.storage,
  basePath: '/storage',
  icon: DatabaseIcon,
  allSitesOnly: true,
  page: () => import('./StoragePage.tsx').then((page) => page.StoragePage),
}
