import { AREA } from '../../shared/areas/index.ts'
import { BackupIcon } from '../../shared/ui/index.ts'
import type { PanelModule } from '../types.ts'

// Backups of the whole instance: managed by administrators of all sites only.
export const backupsModule: PanelModule = {
  id: 'backups',
  label: AREA.backups,
  basePath: '/backups',
  icon: BackupIcon,
  allSitesOnly: true,
  page: () => import('./BackupsPage.tsx').then((page) => page.BackupsPage),
}
