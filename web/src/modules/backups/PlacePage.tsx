import { confirm } from '@ui-sdk/react/alert-dialog'
import { Button } from '@ui-sdk/react/button'
import { toast } from '@ui-sdk/react/toast'
import { useState, type FormEvent, type ReactNode } from 'react'
import { errorMessage } from '../../shared/api/index.ts'
import { AREA } from '../../shared/areas/index.ts'
import { formatDateTime } from '../../shared/format/index.ts'
import { usePageTitle } from '../../shared/hooks/index.ts'
import { useMutation, useQuery, wentThrough } from '../../shared/query/index.ts'
import { hrefFor, navigateTo } from '../../shared/routing/index.ts'
import { ArrowLeftIcon, EmptyState, ErrorState, LoadingState, PageHeader, Section, StatusBadge } from '../../shared/ui/index.ts'
import { backUpNow, backupsKey, backupStatus, changePlace, removePlace, runsKey, runsOf, snapshotsKey, snapshotsOf, testPlace } from './api.ts'
import { ScheduleFields } from './PlaceForm.tsx'
import {
  draftOf,
  KIND_LABEL,
  lastRunText,
  PART_LABEL,
  retentionOf,
  retentionText,
  runSummary,
  scheduleText,
  sizeText,
  statusPoll,
  timesOf,
  validateSchedule,
  whereText,
  type DraftErrors,
  type PlaceDraft,
} from './rules.ts'
import type { Place } from './types.ts'

// One place for backups: how it is doing, when it runs, what it keeps, its runs and the backups there.
export function PlacePage({ id }: { id: string }) {
  const status = useQuery({ queryKey: backupsKey, queryFn: backupStatus, refetchInterval: (q) => statusPoll(q.state.data) })
  const place = status.data?.targets.find((t) => t.id === id) ?? null
  usePageTitle(place?.name ?? AREA.backups)
  const back = (
    <a className="inline-link page-back" href={hrefFor('backups')}>
      <ArrowLeftIcon /> {AREA.backups}
    </a>
  )
  if (status.status === 'pending') return <LoadingState label="Loading the place…" />
  if (status.status === 'error') {
    return <ErrorState title="Couldn't load the place" message={errorMessage(status.error)} onRetry={() => status.refetch()} />
  }
  if (!place) return <EmptyState title="There is no such place for backups" description="It may have been removed." action={back} />
  return <Details place={place} back={back} />
}

function Details({ place, back }: { place: Place; back: ReactNode }) {
  const run = useMutation({ mutationFn: backUpNow, meta: { errorToast: true } })
  const test = useMutation({ mutationFn: testPlace, meta: { changesNoData: true } })
  const remove = useMutation({ mutationFn: removePlace, meta: { errorToast: true } })
  const last = lastRunText(place)
  const busy = place.running !== null || place.requested

  async function runIt() {
    if (await wentThrough(run.mutateAsync(place.id))) toast.success('The backup has started.')
  }

  async function testIt() {
    try {
      const res = await test.mutateAsync(place.id)
      if (res.ok) toast.success('The connection works and the backups are there.')
      else toast.error(res.error ? `${res.error[0].toUpperCase()}${res.error.slice(1)}.` : 'The place does not work.')
    } catch (error) {
      toast.error(errorMessage(error))
    }
  }

  async function removeIt() {
    const yes = await confirm({
      title: `Remove ${place.name}?`,
      description: 'No more backups go there. The backups already there stay; add the place again to use them.',
      confirmLabel: 'Remove place',
      cancelLabel: 'Cancel',
    })
    if (!yes) return
    if (await wentThrough(remove.mutateAsync(place.id))) {
      toast.success(`${place.name} was removed.`)
      navigateTo(hrefFor('backups'))
    }
  }

  return (
    <>
      <PageHeader
        back={back}
        title={place.name}
        description={`${KIND_LABEL[place.settings.kind]}: ${whereText(place.settings)}`}
        actions={
          <Button data-variant="solid" disabled={run.isPending || busy} onClick={() => void runIt()}>
            Back up now
          </Button>
        }
        meta={<StatusBadge tone={last.tone}>{last.text}</StatusBadge>}
      />
      {place.last_run?.status === 'failed' && !busy ? (
        <p className="notice" role="status">
          The last backup failed: {place.last_run.error || 'the reason is in the server log.'}
          {place.last_success ? ` The last one that worked is from ${formatDateTime(place.last_success.finished_at)}.` : ''}
        </p>
      ) : null}
      <ScheduleSection key={place.updated_at} place={place} />
      <RunsSection place={place} />
      <SnapshotsSection place={place} />
      <Section
        title="Connection"
        description="How OwnCMS reaches the place. Passwords and keys are kept locked and never shown again."
        actions={
          <>
            <Button disabled={test.isPending} onClick={() => void testIt()}>
              {test.isPending ? 'Testing…' : 'Test connection'}
            </Button>
            <Button render={<a href={hrefFor('backups', place.id, 'connection')} />}>Change connection</Button>
          </>
        }
      >
        <ul className="record-facts backups-facts">
          <li>{KIND_LABEL[place.settings.kind]}</li>
          <li className="backups-where">{whereText(place.settings)}</li>
          <li>Added by {place.created_by || 'someone'} on {formatDateTime(place.created_at)}</li>
        </ul>
      </Section>
      <Section
        title="Remove this place"
        tone="danger"
        description="No more backups go there. The backups already there are not deleted."
        actions={
          <Button data-variant="danger" disabled={remove.isPending} onClick={() => void removeIt()}>
            Remove place
          </Button>
        }
      >
        {null}
      </Section>
    </>
  )
}

function ScheduleSection({ place }: { place: Place }) {
  const [draft, setDraft] = useState<PlaceDraft>(() => draftOf(place))
  const [errors, setErrors] = useState<DraftErrors>({})
  const [problem, setProblem] = useState<string | null>(null)
  const save = useMutation({ mutationFn: changePlace })
  const dirty = draft.times !== draftOf(place).times || JSON.stringify(retentionOf(draft)) !== JSON.stringify(place.retention)

  function set<K extends keyof PlaceDraft>(key: K, value: PlaceDraft[K]) {
    setDraft((d) => ({ ...d, [key]: value }))
    setErrors((e) => ({ ...e, [key]: undefined }))
    setProblem(null)
  }

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const found = validateSchedule(draft)
    if (Object.values(found).some(Boolean)) {
      setErrors(found)
      return
    }
    try {
      await save.mutateAsync({ id: place.id, schedule: { times: timesOf(draft) }, retention: retentionOf(draft) })
      toast.success('The schedule was saved.')
    } catch (error) {
      setProblem(errorMessage(error))
    }
  }

  return (
    <Section
      title="Schedule and keeping"
      description={`${scheduleText(place.schedule.times)}${place.next_run ? `, next on ${formatDateTime(place.next_run)}` : ''}. ${retentionText(place.retention)}.`}
    >
      <form className="form backups-form" onSubmit={submit} noValidate>
        <ScheduleFields draft={draft} errors={errors} set={set} />
        {problem ? (
          <p className="form-error" role="alert">
            {problem}
          </p>
        ) : null}
        <div className="form-actions">
          <Button type="submit" data-variant="solid" disabled={save.isPending || !dirty}>
            Save schedule
          </Button>
        </div>
      </form>
    </Section>
  )
}

function RunsSection({ place }: { place: Place }) {
  // Loads again when a run ended (the newest run changes).
  const runs = useQuery({ queryKey: [...runsKey(place.id), place.last_run?.id ?? ''], queryFn: () => runsOf(place.id) })
  return (
    <Section title="Recent runs" description="The last backups to this place, newest first.">
      {runs.status === 'pending' ? <LoadingState label="Loading the runs…" /> : null}
      {runs.status === 'error' ? <ErrorState title="Couldn't load the runs" message={errorMessage(runs.error)} onRetry={() => runs.refetch()} /> : null}
      {runs.status === 'success' && runs.data.length === 0 ? <p className="muted">No backup ran yet.</p> : null}
      {runs.status === 'success' && runs.data.length > 0 ? (
        <ul className="record-list" aria-label="Recent runs">
          {runs.data.map((r) => (
            <li className="record-row" key={r.id}>
              <div className="record-main">
                <h3 className="record-title backups-run-title">
                  {formatDateTime(r.finished_at)}{' '}
                  <StatusBadge tone={r.status === 'failed' ? 'warning' : 'positive'}>{r.status === 'failed' ? 'Failed' : 'Done'}</StatusBadge>
                </h3>
                <p className="backups-run-summary">{runSummary(r)}</p>
                <ul className="record-facts">
                  <li>{r.trigger === 'manual' ? 'Started by hand' : 'On schedule'}</li>
                  {r.parts.map((p) => (
                    <li key={p.name}>
                      {PART_LABEL[p.name] ?? p.name}: {sizeText(p.bytes)}
                    </li>
                  ))}
                </ul>
                {r.skipped_first.length > 0 ? (
                  <ul className="backups-skipped">
                    {r.skipped_first.map((s) => (
                      <li key={s.path}>
                        <code>{s.path}</code>: {s.reason}
                      </li>
                    ))}
                  </ul>
                ) : null}
              </div>
            </li>
          ))}
        </ul>
      ) : null}
    </Section>
  )
}

function SnapshotsSection({ place }: { place: Place }) {
  const [open, setOpen] = useState(false)
  const snaps = useQuery({
    queryKey: [...snapshotsKey(place.id), place.last_success?.id ?? ''],
    queryFn: () => snapshotsOf(place.id),
    enabled: open,
    meta: { slow: true },
  })
  return (
    <Section
      title="Backups kept there"
      description="Read from the place itself. Restore one on the server's command line, as the guide to backups shows."
      actions={open ? null : <Button onClick={() => setOpen(true)}>Show backups</Button>}
    >
      {!open ? null : snaps.status === 'pending' ? (
        <LoadingState label="Reading the backups at the place…" />
      ) : snaps.status === 'error' ? (
        <ErrorState title="Couldn't read the backups" message={errorMessage(snaps.error)} onRetry={() => snaps.refetch()} />
      ) : snaps.data.length === 0 ? (
        <p className="muted">There are no backups there yet.</p>
      ) : (
        <ul className="record-list" aria-label="Backups kept there">
          {snaps.data.map((s) => (
            <li className="record-row" key={s.id}>
              <div className="record-main">
                <h3 className="record-title">{formatDateTime(s.time)}</h3>
                <ul className="record-facts">
                  {s.error ? (
                    <li>{s.error}</li>
                  ) : (
                    <>
                      <li>
                        {s.files} files, {sizeText(s.bytes)}
                      </li>
                      <li className="backups-where">
                        Name for restoring: <code>{s.id}</code>
                      </li>
                    </>
                  )}
                </ul>
              </div>
            </li>
          ))}
        </ul>
      )}
    </Section>
  )
}
