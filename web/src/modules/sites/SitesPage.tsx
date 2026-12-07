import { errorMessage } from '../../shared/api/index.ts'
import { ErrorState, LoadingState } from '../../shared/ui/index.ts'
import type { ModuleProps } from '../types.ts'
import { EntriesPage } from './content/EntriesPage.tsx'
import { EntryEditor } from './content/EntryEditor.tsx'
import { HistoryPage } from './content/HistoryPage.tsx'
import { MediaPage } from './media/MediaPage.tsx'
import { MediumPage } from './media/MediumPage.tsx'
import { SearchPage } from './content/SearchPage.tsx'
import { TypeEditor } from './content/TypeEditor.tsx'
import { TypesPage } from './content/TypesPage.tsx'
import { SiteNotFound, SiteOverview } from './SiteOverview.tsx'
import { SiteSettings, SiteWebhook } from './SiteSettings.tsx'
import { SitesList } from './SitesList.tsx'
import { useSite } from './useSite.ts'

// The pages of a site's content, below #/sites/<key>:
//
//   types                     the content types (administrators)
//   types/new, types/<type>   adding and changing a content type
//   content/<type>            the entries of a content type
//   content/<type>/new        writing an entry
//   content/<type>/<id>       changing an entry; …/history its versions
//   media, media/<id>         the images and files, and one of them
//   search?q=                 finding entries by their words
function ContentPage({ siteKey, segments }: { siteKey: string; segments: string[] }) {
  const { sites, site } = useSite(siteKey)
  if (sites.status === 'pending') return <LoadingState label="Loading the site…" />
  if (sites.status === 'error') {
    return <ErrorState title="Couldn't load the site" message={errorMessage(sites.error)} onRetry={() => sites.refetch()} />
  }
  if (!site) return <SiteNotFound />
  const [area, type, id, more, ...rest] = segments
  if (rest.length > 0) return <SiteOverview siteKey={siteKey} missingPage />
  if (area === 'types') {
    if (!type && !id) return <TypesPage site={site} />
    if (type && !id) return <TypeEditor site={site} typeKey={type === 'new' ? null : type} />
  }
  if (area === 'search' && !type) return <SearchPage site={site} />
  if (area === 'media' && !id) {
    return type ? <MediumPage site={site} id={type} /> : <MediaPage site={site} />
  }
  if (area === 'content' && type) {
    if (!id) return <EntriesPage site={site} typeKey={type} />
    if (!more) return <EntryEditor site={site} typeKey={type} entryId={id === 'new' ? null : id} />
    if (more === 'history' && id !== 'new') return <HistoryPage site={site} typeKey={type} entryId={id} />
  }
  return <SiteOverview siteKey={siteKey} missingPage />
}

// #/sites lists the sites, #/sites/<key> is a site's overview, #/sites/<key>/settings its settings, and the
// content pages below it.
export function SitesPage({ segments }: ModuleProps) {
  const [key, page, ...rest] = segments
  if (!key) return <SitesList />
  if (!page && rest.length === 0) return <SiteOverview siteKey={key} />
  if (page === 'settings' && rest.length === 0) return <SiteSettings siteKey={key} />
  if (page === 'settings' && rest[0] === 'webhooks' && rest.length === 2) return <SiteWebhook siteKey={key} id={rest[1]} />
  if (page === 'types' || page === 'content' || page === 'media' || page === 'search') return <ContentPage siteKey={key} segments={[page, ...rest]} />
  return <SiteOverview siteKey={key} missingPage />
}
