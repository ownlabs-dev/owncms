import './sites.css'
import './content/content.css'
import './media/media.css'
import { GlobeIcon } from '../../shared/ui/index.ts'
import { AREA } from '../../shared/areas/index.ts'
import type { PanelModule } from '../types.ts'

export { listSites, sitesKey } from './api.ts'
export { listTypes, typesKey } from './content/api.ts'
export type { ContentType } from './content/types.ts'
export { siteHref, siteHue, siteInitials, siteKeyFromSegments, SITES } from './rules.ts'
export type { Site } from './types.ts'

export const sitesModule: PanelModule = {
  id: 'sites',
  label: AREA.sites,
  basePath: '/sites',
  icon: GlobeIcon,
  page: () => import('./SitesPage.tsx').then((page) => page.SitesPage),
}
