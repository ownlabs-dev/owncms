import { errorMessage } from '../../shared/api/index.ts'
import { formatDate, isoTimestamp } from '../../shared/format/index.ts'
import { usePageTitle } from '../../shared/hooks/index.ts'
import { hrefFor } from '../../shared/routing/index.ts'
import { useSession } from '../../shared/session/index.ts'
import { EmptyState, ErrorState, LoadingState, PageHeader, Section, StatusBadge } from '../../shared/ui/index.ts'
import { languageName, siteHref } from './rules.ts'
import { useSite } from './useSite.ts'

export function SiteNotFound() {
  return (
    <EmptyState
      title="Site not found"
      description="It doesn't exist (anymore), or you don't work on it."
      action={<a href={hrefFor('sites')}>Go to the sites</a>}
    />
  )
}

// A site's start page. Its content comes here with the next versions.
export function SiteOverview({ siteKey, missingPage = false }: { siteKey: string; missingPage?: boolean }) {
  const { user } = useSession()
  const { sites, site } = useSite(siteKey)
  usePageTitle(missingPage ? 'Page not found' : (site?.name ?? null))

  if (sites.status === 'pending') return <LoadingState label="Loading the site…" />
  if (sites.status === 'error') {
    return <ErrorState title="Couldn't load the site" message={errorMessage(sites.error)} onRetry={() => sites.refetch()} />
  }
  if (!site) return <SiteNotFound />
  if (missingPage) {
    return (
      <EmptyState
        title="Page not found"
        description="This page doesn't exist."
        action={<a href={siteHref(site.key)}>Go to {site.name}</a>}
      />
    )
  }

  return (
    <>
      <PageHeader
        title={site.name}
        description={site.public ? 'Anyone may read what is published.' : 'What is published is read only with a key.'}
        meta={
          <ul className="record-facts">
            <li>{site.languages.map((tag) => languageName(tag)).join(', ')}</li>
            <li>
              Added <time dateTime={isoTimestamp(site.created_at)}>{formatDate(site.created_at)}</time>
            </li>
            {site.public ? null : (
              <li>
                <StatusBadge tone="neutral">Only with a key</StatusBadge>
              </li>
            )}
          </ul>
        }
        actions={user.role === 'admin' ? <a href={siteHref(site.key, 'settings')}>Settings</a> : null}
      />
      <Section title="Content" description="What you and your AI assistants write for this site.">
        <EmptyState
          title="Content comes next"
          description="Soon you describe the kinds of content this site has, such as pages or articles, and write them here."
        />
      </Section>
    </>
  )
}
