import { Button } from '@ui-sdk/react/button'
import { errorMessage } from '../../../shared/api/index.ts'
import { ADD } from '../../../shared/areas/index.ts'
import { usePageTitle } from '../../../shared/hooks/index.ts'
import { useQuery } from '../../../shared/query/index.ts'
import { useSession } from '../../../shared/session/index.ts'
import { EmptyState, ErrorState, LoadingState, PageHeader, Section } from '../../../shared/ui/index.ts'
import { siteHref } from '../rules.ts'
import type { Site } from '../types.ts'
import { listTypes, typesKey } from './api.ts'

// #/sites/<site>/types: the site's content types and their fields, for administrators.
export function TypesPage({ site }: { site: Site }) {
  const { user } = useSession()
  const types = useQuery({ queryKey: typesKey(site.key), queryFn: () => listTypes(site.key) })
  usePageTitle(`Fields and types of ${site.name}`)

  if (user.role !== 'admin') {
    return (
      <EmptyState
        title="Only administrators change the kinds of content"
        description="You write entries of the content types an administrator sets up."
        action={<a href={siteHref(site.key)}>Go to {site.name}</a>}
      />
    )
  }
  if (types.status === 'pending') return <LoadingState label="Loading the content types…" />
  if (types.status === 'error') {
    return <ErrorState title="Couldn't load the content types" message={errorMessage(types.error)} onRetry={() => types.refetch()} />
  }
  return (
    <>
      <PageHeader
        title="Fields and types"
        description={`The kinds of content ${site.name} has, such as pages or articles, and the fields each one has.`}
        actions={
          <Button data-variant="solid" render={<a href={siteHref(site.key, 'types', 'new')} />}>
            {ADD.contentType}
          </Button>
        }
      />
      {types.data.length === 0 ? (
        <EmptyState
          title="No content types yet"
          description="Add the first kind of content, for example Page or Blog post, with the fields it needs."
          action={<a href={siteHref(site.key, 'types', 'new')}>{ADD.contentType}</a>}
        />
      ) : (
        <Section title="Content types">
          <ul className="record-list" aria-label="Content types">
            {types.data.map((type) => (
              <li key={type.id} className="record-row">
                <div className="record-main">
                  <h3 className="record-title">
                    <a href={siteHref(site.key, 'types', type.key)}>{type.name}</a>
                  </h3>
                  {type.description ? <p className="record-note">{type.description}</p> : null}
                  <p className="record-note muted">
                    {type.schema.fields.map((field) => field.label || field.key).join(', ')}
                  </p>
                </div>
                <div className="record-actions">
                  <a href={siteHref(site.key, 'content', type.key)}>Entries</a>
                </div>
              </li>
            ))}
          </ul>
        </Section>
      )}
    </>
  )
}
