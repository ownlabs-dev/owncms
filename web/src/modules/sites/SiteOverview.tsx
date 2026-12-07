import { errorMessage } from '../../shared/api/index.ts'
import { ADD } from '../../shared/areas/index.ts'
import { formatDate, formatDateTime, isoTimestamp } from '../../shared/format/index.ts'
import { useQueries, useQuery } from '../../shared/query/index.ts'
import { usePageTitle } from '../../shared/hooks/index.ts'
import { hrefFor } from '../../shared/routing/index.ts'
import { useSession } from '../../shared/session/index.ts'
import { EmptyState, ErrorState, LoadingState, PageHeader, Section, StatusBadge } from '../../shared/ui/index.ts'
import { entriesKey, listEntries, listTypes, typesKey } from './content/api.ts'
import { describeBy, STATUS } from './content/entries.ts'
import { SearchForm } from './content/SearchPage.tsx'
import type { ContentType } from './content/types.ts'
import { languageName, siteHref } from './rules.ts'
import type { Site } from './types.ts'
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

const RECENT = 5

// The site's content types with how many entries each has, and the entries changed last.
function Content({ site, admin }: { site: Site; admin: boolean }) {
  const types = useQuery({ queryKey: typesKey(site.key), queryFn: () => listTypes(site.key) })
  const lists = useQueries({
    queries: (types.data ?? []).map((type) => ({
      queryKey: entriesKey(site.key, type.key, '', 0, RECENT),
      queryFn: () => listEntries(site.key, type.key, '', 0, RECENT),
    })),
  })
  if (types.status === 'pending') return <LoadingState label="Loading the content…" />
  if (types.status === 'error') {
    return <ErrorState title="Couldn't load the content" message={errorMessage(types.error)} onRetry={() => types.refetch()} />
  }
  if (types.data.length === 0) {
    return (
      <Section title="Content" description="What you and your AI assistants write for this site.">
        <EmptyState
          title="No kinds of content yet"
          description={
            admin
              ? 'Describe the kinds of content this site has, such as pages or articles, with the fields they need.'
              : 'An administrator sets up the kinds of content this site has; then you write them here.'
          }
          action={admin ? <a href={siteHref(site.key, 'types', 'new')}>{ADD.contentType}</a> : undefined}
        />
      </Section>
    )
  }
  const recent = lists
    .flatMap((list, index) => (list.data?.entries ?? []).map((entry) => ({ entry, type: types.data[index] as ContentType })))
    .sort((a, b) => b.entry.updated_at.localeCompare(a.entry.updated_at))
    .slice(0, RECENT)
  return (
    <>
      <Section title="Content" description="The kinds of content of this site. Open one to see and write its entries.">
        <ul className="record-list" aria-label="Content types">
          {types.data.map((type, index) => {
            const total = lists[index]?.data?.total
            return (
              <li key={type.id} className="record-row">
                <div className="record-main">
                  <h3 className="record-title">
                    <a href={siteHref(site.key, 'content', type.key)}>{type.name}</a>
                  </h3>
                  <ul className="record-facts">
                    <li>{total === undefined ? 'Counting…' : total === 1 ? '1 entry' : `${total} entries`}</li>
                    {type.description ? <li>{type.description}</li> : null}
                  </ul>
                </div>
                <div className="record-actions">
                  <a href={siteHref(site.key, 'content', type.key, 'new')}>{ADD.entry}</a>
                </div>
              </li>
            )
          })}
        </ul>
      </Section>
      {recent.length > 0 ? (
        <Section title="Changed last">
          <ul className="record-list" aria-label="Changed last">
            {recent.map(({ entry, type }) => {
              const status = STATUS[entry.status]
              return (
                <li key={entry.id} className="record-row">
                  <div className="record-main">
                    <h3 className="record-title">
                      <a href={siteHref(site.key, 'content', type.key, entry.id)}>{entry.title || 'Untitled'}</a>
                    </h3>
                    <ul className="record-facts">
                      <li>{type.name}</li>
                      <li>
                        <StatusBadge tone={status.tone}>{status.label}</StatusBadge>
                      </li>
                      <li>
                        <time dateTime={isoTimestamp(entry.updated_at)}>{formatDateTime(entry.updated_at)}</time> by {describeBy(entry.updated_by)}
                      </li>
                    </ul>
                  </div>
                </li>
              )
            })}
          </ul>
        </Section>
      ) : null}
    </>
  )
}

// A site's start page: its content and what changed last.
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
      <SearchForm site={site} />
      <Content site={site} admin={user.role === 'admin'} />
    </>
  )
}
