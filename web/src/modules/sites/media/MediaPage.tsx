import { errorMessage } from '../../../shared/api/index.ts'
import { usePageTitle } from '../../../shared/hooks/index.ts'
import { keepPreviousData, useQuery } from '../../../shared/query/index.ts'
import { hrefWithQuery, useSearchParams } from '../../../shared/routing/index.ts'
import { EmptyState, ErrorState, LoadingState, PageHeader, PageTabs, Section } from '../../../shared/ui/index.ts'
import { siteHref } from '../rules.ts'
import type { Site } from '../types.ts'
import { listMedia, mediaKey, mediumFileHref } from './api.ts'
import { altText, isImage, kindLabel, mediumFacts } from './rules.ts'
import type { MediaKind, Medium } from './types.ts'
import { Uploader } from './Uploader.tsx'

const PAGE = 48

const FILTERS: { id: MediaKind; label: string }[] = [
  { id: '', label: 'All' },
  { id: 'image', label: 'Images' },
  { id: 'file', label: 'Other files' },
]

// A small picture of a medium: the image itself, or a tile naming the kind of file.
export function MediumThumb({ site, language, medium }: { site: string; language: string; medium: Medium }) {
  if (isImage(medium)) {
    return <img className="medium-thumb" src={mediumFileHref(site, medium.id)} alt={altText(medium, language)} loading="lazy" />
  }
  return (
    <span className="medium-thumb medium-thumb-file" aria-hidden="true">
      {kindLabel(medium.type)}
    </span>
  )
}

// #/sites/<site>/media?kind=&page=: the site's images and files, the newest first, and uploading new ones.
export function MediaPage({ site }: { site: Site }) {
  const query = useSearchParams()
  const kind: MediaKind = FILTERS.some((f) => f.id === query.get('kind')) ? ((query.get('kind') ?? '') as MediaKind) : ''
  const page = Math.max(0, Number.parseInt(query.get('page') ?? '0', 10) || 0)
  const media = useQuery({
    queryKey: mediaKey(site.key, kind, page * PAGE, PAGE),
    queryFn: () => listMedia(site.key, kind, page * PAGE, PAGE),
    placeholderData: keepPreviousData,
  })
  usePageTitle(`Images and files of ${site.name}`)
  const href = (next: { kind?: MediaKind; page?: number }) => {
    const params: Record<string, string> = {}
    const k = next.kind ?? kind
    if (k) params.kind = k
    if (next.page) params.page = String(next.page)
    return hrefWithQuery(['sites', site.key, 'media'], params)
  }
  const total = media.data?.total ?? 0

  return (
    <>
      <PageHeader title="Images and files" description={`What ${site.name}'s entries show and link to.`} />
      <Section title="Upload">
        <Uploader site={site.key} />
      </Section>
      <PageTabs label="Which images and files" current={kind} tabs={FILTERS.map((f) => ({ id: f.id, label: f.label, href: href({ kind: f.id }) }))} />
      {media.status === 'pending' ? <LoadingState label="Loading the images and files…" /> : null}
      {media.status === 'error' ? (
        <ErrorState title="Couldn't load the images and files" message={errorMessage(media.error)} onRetry={() => media.refetch()} />
      ) : null}
      {media.status === 'success' && total === 0 ? (
        <EmptyState
          title={kind === 'image' ? 'No images yet' : kind === 'file' ? 'No other files yet' : 'No images or files yet'}
          description="Upload them above, or let an AI assistant upload them; then choose them in entries."
        />
      ) : null}
      {media.status === 'success' && total > 0 ? (
        <Section title={FILTERS.find((f) => f.id === kind)?.label ?? 'All'} description={`${total} in all, the newest first.`}>
          <ul className="media-grid" aria-label="Images and files">
            {media.data.media.map((medium) => (
              <li key={medium.id} className="media-card">
                <a href={siteHref(site.key, 'media', medium.id)} className="media-card-link">
                  <MediumThumb site={site.key} language={site.default_language} medium={medium} />
                  <h3 className="media-card-name">{medium.name}</h3>
                </a>
                <p className="muted media-card-facts">{mediumFacts(medium)}</p>
              </li>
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
