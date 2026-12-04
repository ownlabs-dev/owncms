import { Button } from '@ui-sdk/react/button'
import { toast } from '@ui-sdk/react/toast'
import { ApiError, errorMessage } from '../../../shared/api/index.ts'
import { ADD } from '../../../shared/areas/index.ts'
import { formatDateTime, isoTimestamp } from '../../../shared/format/index.ts'
import { usePageTitle } from '../../../shared/hooks/index.ts'
import { keepPreviousData, useMutation, useQuery, wentThrough } from '../../../shared/query/index.ts'
import { hrefWithQuery, useSearchParams } from '../../../shared/routing/index.ts'
import { EmptyState, ErrorState, LoadingState, PageHeader, PageTabs, Section, StatusBadge } from '../../../shared/ui/index.ts'
import { siteHref } from '../rules.ts'
import type { Site } from '../types.ts'
import { entriesKey, entryAction, getType, listEntries, typeKey } from './api.ts'
import { describeBy, FILTERS, STATUS } from './entries.ts'
import type { ContentType, Entry } from './types.ts'

const PAGE = 50

function EntryRow({ site, type, entry }: { site: Site; type: ContentType; entry: Entry }) {
  const restore = useMutation({ mutationFn: entryAction, meta: { errorToast: true } })
  const status = STATUS[entry.status]
  const name = entry.title || 'Untitled'
  return (
    <li className="record-row">
      <div className="record-main">
        <h3 className="record-title">
          {entry.status === 'deleted' ? name : <a href={siteHref(site.key, 'content', type.key, entry.id)}>{name}</a>}
        </h3>
        <ul className="record-facts">
          <li>
            <StatusBadge tone={status.tone}>{status.label}</StatusBadge>
          </li>
          <li>
            Changed <time dateTime={isoTimestamp(entry.updated_at)}>{formatDateTime(entry.updated_at)}</time> by {describeBy(entry.updated_by)}
          </li>
          <li className="field-key">{entry.slug}</li>
        </ul>
      </div>
      {entry.status === 'deleted' ? (
        <div className="record-actions">
          <Button
            disabled={restore.isPending}
            onClick={async () => {
              if (await wentThrough(restore.mutateAsync({ site: site.key, id: entry.id, action: 'restore' }))) {
                toast.success(`${name} is back.`)
              }
            }}
          >
            Restore<span className="visually-hidden"> {name}</span>
          </Button>
        </div>
      ) : null}
    </li>
  )
}

// #/sites/<site>/content/<type>?status=&page=: a content type's entries, the most recently changed first.
export function EntriesPage({ site, typeKey: key }: { site: Site; typeKey: string }) {
  const query = useSearchParams()
  const status = FILTERS.some((filter) => filter.id === query.get('status')) ? (query.get('status') ?? '') : ''
  const page = Math.max(0, Number.parseInt(query.get('page') ?? '0', 10) || 0)
  const type = useQuery({ queryKey: typeKey(site.key, key), queryFn: () => getType(site.key, key) })
  const entries = useQuery({
    queryKey: entriesKey(site.key, key, status, page * PAGE, PAGE),
    queryFn: () => listEntries(site.key, key, status, page * PAGE, PAGE),
    placeholderData: keepPreviousData,
  })
  usePageTitle(type.data?.name ?? null)

  if (type.status === 'pending') return <LoadingState label="Loading the entries…" />
  if (type.status === 'error') {
    if (type.error instanceof ApiError && type.error.status === 404) {
      return (
        <EmptyState
          title="Content type not found"
          description="It doesn't exist (anymore)."
          action={<a href={siteHref(site.key)}>Go to {site.name}</a>}
        />
      )
    }
    return <ErrorState title="Couldn't load the content type" message={errorMessage(type.error)} onRetry={() => type.refetch()} />
  }
  const t = type.data
  const href = (next: { status?: string; page?: number }) => {
    const params: Record<string, string> = {}
    const s = next.status ?? status
    const p = next.page ?? 0
    if (s) params.status = s
    if (p > 0) params.page = String(p)
    return hrefWithQuery(['sites', site.key, 'content', key], params)
  }
  const total = entries.data?.total ?? 0
  const filterLabel = FILTERS.find((filter) => filter.id === status)?.label ?? ''

  return (
    <>
      <PageHeader
        title={t.name}
        description={t.description || `The ${t.name} entries of ${site.name}.`}
        actions={
          <Button data-variant="solid" render={<a href={siteHref(site.key, 'content', key, 'new')} />}>
            {ADD.entry}
          </Button>
        }
      />
      <PageTabs
        label="Which entries"
        current={status}
        tabs={FILTERS.map((filter) => ({ id: filter.id, label: filter.label, href: href({ status: filter.id }) }))}
      />
      {entries.status === 'pending' ? <LoadingState label="Loading the entries…" /> : null}
      {entries.status === 'error' ? (
        <ErrorState title="Couldn't load the entries" message={errorMessage(entries.error)} onRetry={() => entries.refetch()} />
      ) : null}
      {entries.status === 'success' && total === 0 ? (
        <EmptyState
          title={status === 'deleted' ? 'The bin is empty' : status ? `No ${filterLabel.toLowerCase()} entries` : 'No entries yet'}
          description={
            status === 'deleted'
              ? 'Deleted entries stay here for 30 days and can be restored until then.'
              : `Write the first ${t.name}, or let an AI assistant write it.`
          }
          action={status ? undefined : <a href={siteHref(site.key, 'content', key, 'new')}>{ADD.entry}</a>}
        />
      ) : null}
      {entries.status === 'success' && total > 0 ? (
        <Section
          title={status === 'deleted' ? 'In the bin' : filterLabel === 'Current' ? 'Entries' : `${filterLabel} entries`}
          description={status === 'deleted' ? 'Deleted entries stay here for 30 days.' : `${total} in all, the most recently changed first.`}
        >
          <ul className="record-list" aria-label="Entries">
            {entries.data.entries.map((entry) => (
              <EntryRow key={entry.id} site={site} type={t} entry={entry} />
            ))}
          </ul>
          {total > PAGE ? (
            <nav className="pager" aria-label="Pages">
              {page > 0 ? <a href={href({ page: page - 1 })}>Newer</a> : <span />}
              <span className="muted">
                {page * PAGE + 1}–{Math.min(total, (page + 1) * PAGE)} of {total}
              </span>
              {(page + 1) * PAGE < total ? <a href={href({ page: page + 1 })}>Older</a> : <span />}
            </nav>
          ) : null}
        </Section>
      ) : null}
    </>
  )
}
