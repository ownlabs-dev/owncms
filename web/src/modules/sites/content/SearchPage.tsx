import { Button } from '@ui-sdk/react/button'
import { Input } from '@ui-sdk/react/input'
import { useState, type FormEvent } from 'react'
import { errorMessage } from '../../../shared/api/index.ts'
import { usePageTitle } from '../../../shared/hooks/index.ts'
import { keepPreviousData, useQuery } from '../../../shared/query/index.ts'
import { hrefWithQuery, navigateTo, useSearchParams } from '../../../shared/routing/index.ts'
import { EmptyState, ErrorState, LoadingState, PageHeader, Section, StatusBadge } from '../../../shared/ui/index.ts'
import { languageName, siteHref } from '../rules.ts'
import type { Site } from '../types.ts'
import { listTypes, searchEntries, searchKey, typesKey } from './api.ts'
import { STATUS } from './entries.ts'
import { markMatches, searchWords } from './search.ts'
import type { SearchResult } from './types.ts'

const PAGE = 20

const searchHref = (site: string, words: string, page = 0) =>
  hrefWithQuery(['sites', site, 'search'], page > 0 ? { q: words, page: String(page) } : { q: words })

// The search field of a site: it opens the search page with the words.
export function SearchForm({ site, words = '', autoFocus = false }: { site: Site; words?: string; autoFocus?: boolean }) {
  const [value, setValue] = useState(words)
  function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (value.trim()) navigateTo(searchHref(site.key, value.trim()))
  }
  return (
    <form role="search" className="search-form" onSubmit={submit}>
      <Input
        type="search"
        aria-label={`Search the content of ${site.name}`}
        placeholder="Search the content"
        value={value}
        autoFocus={autoFocus}
        maxLength={200}
        onValueChange={setValue}
      />
      <Button type="submit">Search</Button>
    </form>
  )
}

// Text with the words that match marked.
function Marked({ text, words }: { text: string; words: string[] }) {
  return markMatches(text, words).map((part, index) => (part.match ? <mark key={index}>{part.text}</mark> : part.text))
}

function ResultRow({ site, result, typeName, words }: { site: Site; result: SearchResult; typeName: string; words: string[] }) {
  const status = STATUS[result.status]
  return (
    <li className="record-row">
      <div className="record-main">
        <h3 className="record-title">
          <a href={siteHref(site.key, 'content', result.type, result.id)}>
            {result.title ? <Marked text={result.title} words={words} /> : 'Untitled'}
          </a>
        </h3>
        {result.snippet ? (
          <p className="search-snippet">
            <Marked text={result.snippet} words={words} />
          </p>
        ) : null}
        <ul className="record-facts">
          <li>{typeName}</li>
          {status ? (
            <li>
              <StatusBadge tone={status.tone}>{status.label}</StatusBadge>
            </li>
          ) : null}
          {site.languages.length > 1 ? <li>{languageName(result.language)}</li> : null}
        </ul>
      </div>
    </li>
  )
}

// #/sites/<site>/search?q=&page=: the entries of a site with every word, in their current drafts, the best matches first.
export function SearchPage({ site }: { site: Site }) {
  const query = useSearchParams()
  const words = (query.get('q') ?? '').trim()
  const page = Math.max(0, Number.parseInt(query.get('page') ?? '0', 10) || 0)
  const wanted = searchWords(words)
  usePageTitle(words ? `Search: ${words}` : 'Search')
  const types = useQuery({ queryKey: typesKey(site.key), queryFn: () => listTypes(site.key) })
  const found = useQuery({
    queryKey: searchKey(site.key, words, page * PAGE, PAGE),
    queryFn: () => searchEntries(site.key, words, page * PAGE, PAGE),
    enabled: wanted.length > 0,
    placeholderData: keepPreviousData,
  })
  const typeName = (key: string) => types.data?.find((type) => type.key === key)?.name ?? key
  const total = found.data?.total ?? 0

  return (
    <>
      <PageHeader title="Search" description={`Find entries of ${site.name} by the words in their title and text.`} />
      {/* A new search starts a new field, so it shows the words of the address. */}
      <SearchForm key={words} site={site} words={words} autoFocus={!words} />
      {words && wanted.length === 0 ? (
        <EmptyState title="Nothing to look for" description="Type words with letters or digits; signs such as quotes or * don't count." />
      ) : null}
      {wanted.length > 0 && found.status === 'pending' ? <LoadingState label="Searching…" /> : null}
      {wanted.length > 0 && found.status === 'error' ? (
        <ErrorState title="Couldn't search" message={errorMessage(found.error)} onRetry={() => found.refetch()} />
      ) : null}
      {wanted.length > 0 && found.status === 'success' && total === 0 ? (
        <EmptyState
          title="Nothing found"
          description="No entry has all of these words. Try fewer or shorter words; archived entries and the bin are not searched."
        />
      ) : null}
      {wanted.length > 0 && found.status === 'success' && total > 0 ? (
        <Section
          title="Found"
          description={`${total === 1 ? '1 entry' : `${total} entries`} with ${wanted.length === 1 ? 'this word' : 'all of these words'}, the best matches first.`}
        >
          <ul className="record-list search-results" aria-label="Entries found">
            {found.data.results.map((result) => (
              <ResultRow key={result.id} site={site} result={result} typeName={typeName(result.type)} words={wanted} />
            ))}
          </ul>
          {total > PAGE ? (
            <nav className="pager" aria-label="Pages">
              {page > 0 ? <a href={searchHref(site.key, words, page - 1)}>Better matches</a> : <span />}
              <span className="muted">
                {page * PAGE + 1}–{Math.min(total, (page + 1) * PAGE)} of {total}
              </span>
              {(page + 1) * PAGE < total ? <a href={searchHref(site.key, words, page + 1)}>More</a> : <span />}
            </nav>
          ) : null}
        </Section>
      ) : null}
    </>
  )
}
