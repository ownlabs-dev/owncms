import { Button } from '@ui-sdk/react/button'
import { DialogClose } from '@ui-sdk/react/dialog'
import { toast } from '@ui-sdk/react/toast'
import { useState } from 'react'
import { ApiError, errorMessage } from '../../../shared/api/index.ts'
import { formatDateTime, isoTimestamp } from '../../../shared/format/index.ts'
import { usePageTitle } from '../../../shared/hooks/index.ts'
import { useMutation, useQuery } from '../../../shared/query/index.ts'
import { hrefWithQuery, navigateTo, useSearchParams } from '../../../shared/routing/index.ts'
import { ArrowLeftIcon, EmptyState, ErrorState, FormDialog, LoadingState, PageHeader, Section, StatusBadge } from '../../../shared/ui/index.ts'
import { languageName, siteHref } from '../rules.ts'
import type { Site } from '../types.ts'
import { diffKey, diffRevisions, entryKey, getEntry, listRevisions, revertEntry, revisionsKey } from './api.ts'
import { actionLabel, changeLabel, describeBy, groupDiff, showValue, STATUS } from './entries.ts'
import type { Diff, Entry, Revision } from './types.ts'

function Lines({ lines }: { lines: NonNullable<Diff['fields'][number]['lines']> }) {
  return (
    <pre className="diff-lines">
      {lines.map((line, index) => (
        <span key={index} className="diff-line" data-op={line.op}>
          <span className="diff-op" aria-hidden="true">
            {line.op === '=' ? ' ' : line.op}
          </span>
          <span className="visually-hidden">{line.op === '+' ? 'Added: ' : line.op === '-' ? 'Removed: ' : ''}</span>
          {line.text || ' '}
          {'\n'}
        </span>
      ))}
    </pre>
  )
}

function DiffView({ diff }: { diff: Diff }) {
  const groups = groupDiff(diff.fields)
  return (
    <div className="diff">
      {diff.status ? (
        <p>
          Status: {STATUS[diff.status[0] as Revision['status']]?.label ?? diff.status[0]} → {STATUS[diff.status[1] as Revision['status']]?.label ?? diff.status[1]}
        </p>
      ) : null}
      {diff.slug ? (
        <p>
          Short name: <span className="field-key">{diff.slug[0]}</span> → <span className="field-key">{diff.slug[1]}</span>
        </p>
      ) : null}
      {groups.length === 0 && !diff.status && !diff.slug ? <p className="muted">No field changed.</p> : null}
      {groups.map((group) => (
        <div key={group.field} className="diff-field">
          <h3>{group.label}</h3>
          {group.changes.map((change, index) => (
            <div key={index} className="diff-change">
              <p className="muted">
                {changeLabel(change.change)}
                {change.language ? ` in ${languageName(change.language)}` : ''}
              </p>
              {change.lines && change.lines.length > 0 ? (
                <Lines lines={change.lines} />
              ) : (
                <dl className="diff-values">
                  {change.change !== 'added' ? (
                    <>
                      <dt>Before</dt>
                      <dd>{showValue(change.before)}</dd>
                    </>
                  ) : null}
                  {change.change !== 'removed' ? (
                    <>
                      <dt>After</dt>
                      <dd>{showValue(change.after)}</dd>
                    </>
                  ) : null}
                </dl>
              )}
            </div>
          ))}
        </div>
      ))}
    </div>
  )
}

function GoBack({ revision, onConfirm }: { revision: Revision; onConfirm: () => Promise<void> }) {
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)
  return (
    <div className="form">
      <p>
        The values of version {revision.number} become the draft again. Visitors see them only after you publish. The versions in between
        stay in the history.
      </p>
      {error ? (
        <p className="form-error" role="alert">
          {error}
        </p>
      ) : null}
      <div className="form-actions">
        <DialogClose disabled={busy}>Cancel</DialogClose>
        <Button
          data-variant="solid"
          disabled={busy}
          onClick={async () => {
            setBusy(true)
            try {
              await onConfirm()
            } catch (failure) {
              setError(errorMessage(failure))
              setBusy(false)
            }
          }}
        >
          {busy ? 'Going back…' : `Go back to version ${revision.number}`}
        </Button>
      </div>
    </div>
  )
}

function History({ site, typeKey, entry }: { site: Site; typeKey: string; entry: Entry }) {
  const query = useSearchParams()
  const [limit, setLimit] = useState(50)
  const [reverting, setReverting] = useState<Revision | null>(null)
  const revisions = useQuery({ queryKey: revisionsKey(site.key, entry.id, limit), queryFn: () => listRevisions(site.key, entry.id, limit) })
  const newest = revisions.data?.revisions[0]?.number ?? 0
  const to = Number(query.get('to')) || newest
  const from = query.has('from') ? Number(query.get('from')) || 0 : Math.max(to - 1, 0)
  const diff = useQuery({
    queryKey: diffKey(site.key, entry.id, from, to),
    queryFn: () => diffRevisions(site.key, entry.id, from, to),
    enabled: to > 0,
  })
  const revert = useMutation({ mutationFn: revertEntry })
  const compareHref = (f: number, t: number) => hrefWithQuery(['sites', site.key, 'content', typeKey, entry.id, 'history'], { from: String(f), to: String(t) })

  if (revisions.status === 'pending') return <LoadingState label="Loading the history…" />
  if (revisions.status === 'error') {
    return <ErrorState title="Couldn't load the history" message={errorMessage(revisions.error)} onRetry={() => revisions.refetch()} />
  }
  const list = revisions.data.revisions
  return (
    <>
      <Section
        title={from > 0 ? `What changed from version ${from} to ${to}` : `Version ${to}`}
        description={from > 0 ? 'Removed lines are marked −, added ones +.' : 'The first version, compared with nothing.'}
      >
        {diff.status === 'pending' ? <LoadingState label="Comparing…" /> : null}
        {diff.status === 'error' ? <ErrorState title="Couldn't compare" message={errorMessage(diff.error)} onRetry={() => diff.refetch()} /> : null}
        {diff.status === 'success' ? <DiffView diff={diff.data} /> : null}
      </Section>

      <Section title="Versions" description={`${revisions.data.total} in all, the newest first. Every change is kept, with who made it and why.`}>
        <ol className="record-list" aria-label="Versions">
          {list.map((revision) => {
            const status = STATUS[revision.status]
            const compared = revision.number === to
            return (
              <li key={revision.number} className="record-row" data-current={compared ? '' : undefined}>
                <div className="record-main">
                  <h3 className="record-title">
                    Version {revision.number}: {actionLabel(revision.action)}
                  </h3>
                  <ul className="record-facts">
                    <li>{describeBy(revision.by)}</li>
                    <li>
                      <time dateTime={isoTimestamp(revision.at)}>{formatDateTime(revision.at)}</time>
                    </li>
                    {status ? (
                      <li>
                        <StatusBadge tone={status.tone}>{status.label}</StatusBadge>
                      </li>
                    ) : null}
                  </ul>
                  {revision.reason ? <p className="record-note">“{revision.reason}”</p> : null}
                </div>
                <div className="record-actions">
                  {revision.number > 1 ? <a href={compareHref(revision.number - 1, revision.number)}>What changed</a> : null}
                  {revision.number !== newest ? <a href={compareHref(revision.number, newest)}>Compare with now</a> : null}
                  {revision.number !== newest && entry.status !== 'deleted' ? (
                    <Button onClick={() => setReverting(revision)}>
                      Go back to this version<span className="visually-hidden"> {revision.number}</span>
                    </Button>
                  ) : null}
                </div>
              </li>
            )
          })}
        </ol>
        {revisions.data.total > list.length ? (
          <div>
            <Button onClick={() => setLimit((n) => Math.min(n + 100, 200))} disabled={limit >= 200}>
              Show older versions
            </Button>
          </div>
        ) : null}
      </Section>

      <FormDialog
        open={reverting !== null}
        onOpenChange={(open) => (open ? null : setReverting(null))}
        title={reverting ? `Go back to version ${reverting.number}?` : 'Go back?'}
        description="This is a change like any other: it can be undone the same way."
      >
        {reverting ? (
          <GoBack
            revision={reverting}
            onConfirm={async () => {
              await revert.mutateAsync({ site: site.key, id: entry.id, revision: reverting.number, version: entry.version })
              setReverting(null)
              toast.success(`Back to version ${reverting.number}, as a draft.`)
              navigateTo(siteHref(site.key, 'content', typeKey, entry.id))
            }}
          />
        ) : null}
      </FormDialog>
    </>
  )
}

// #/sites/<site>/content/<type>/<id>/history?from=&to=: an entry's versions and what changed between two.
export function HistoryPage({ site, typeKey, entryId }: { site: Site; typeKey: string; entryId: string }) {
  const entry = useQuery({ queryKey: entryKey(site.key, entryId), queryFn: () => getEntry(site.key, entryId) })
  usePageTitle(entry.data ? `History of ${entry.data.title || 'Untitled'}` : null)
  const back = (
    <a className="inline-link page-back" href={siteHref(site.key, 'content', typeKey, entryId)}>
      <ArrowLeftIcon /> {entry.data?.title || 'The entry'}
    </a>
  )
  if (entry.status === 'pending') return <LoadingState label="Loading the history…" />
  if (entry.status === 'error') {
    if (entry.error instanceof ApiError && entry.error.status === 404) {
      return <EmptyState title="Entry not found" description="It doesn't exist (anymore)." action={<a href={siteHref(site.key, 'content', typeKey)}>Entries</a>} />
    }
    return <ErrorState title="Couldn't load the entry" message={errorMessage(entry.error)} onRetry={() => entry.refetch()} />
  }
  return (
    <>
      <PageHeader back={back} title="History" description={`Every version of ${entry.data.title || 'this entry'}.`} />
      <History site={site} typeKey={typeKey} entry={entry.data} />
    </>
  )
}
