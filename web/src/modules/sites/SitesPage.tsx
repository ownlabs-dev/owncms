import type { ModuleProps } from '../types.ts'
import { SiteOverview } from './SiteOverview.tsx'
import { SiteSettings } from './SiteSettings.tsx'
import { SitesList } from './SitesList.tsx'

// #/sites lists the sites, #/sites/<key> is a site's overview, #/sites/<key>/settings its settings.
export function SitesPage({ segments }: ModuleProps) {
  const [key, page, ...rest] = segments
  if (!key) return <SitesList />
  if (!page && rest.length === 0) return <SiteOverview siteKey={key} />
  if (page === 'settings' && rest.length === 0) return <SiteSettings siteKey={key} />
  return <SiteOverview siteKey={key} missingPage />
}
