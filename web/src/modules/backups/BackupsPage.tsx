import { confirm } from '@ui-sdk/react/alert-dialog'
import { Button } from '@ui-sdk/react/button'
import { toast } from '@ui-sdk/react/toast'
import { useState } from 'react'
import { errorMessage } from '../../shared/api/index.ts'
import { ADD, AREA } from '../../shared/areas/index.ts'
import { formatDateTime } from '../../shared/format/index.ts'
import { usePageTitle } from '../../shared/hooks/index.ts'
import { useMutation, useQuery, wentThrough } from '../../shared/query/index.ts'
import { guideHref, hrefFor } from '../../shared/routing/index.ts'
import { EmptyState, ErrorState, LoadingState, PageHeader, RowActions, Section, StatusBadge } from '../../shared/ui/index.ts'
import type { ModuleProps } from '../types.ts'
import { backUpNow, backupsKey, backupStatus, recoveryKey, removePlace } from './api.ts'
import { PlaceForm } from './PlaceForm.tsx'
import { PlacePage } from './PlacePage.tsx'
import { RecoveryKeyDialog } from './RecoveryKeyDialog.tsx'
import { KIND_LABEL, lastRunText, scheduleText, statusPoll, whereText } from './rules.ts'
import type { BackupStatus, Place } from './types.ts'
import './backups.css'

// #/backups lists the places, #/backups/new adds one, #/backups/<id> shows one, #/backups/<id>/connection
// changes how it is reached.
export function BackupsPage({ segments }: ModuleProps) {
  const [id, sub, ...rest] = segments
  if (rest.length > 0 || (sub && sub !== 'connection') || (id === 'new' && sub)) return <NotHere />
  if (id === 'new') return <PlaceForm id={null} />
  if (id && sub === 'connection') return <PlaceForm key={id} id={id} />
  if (id) return <PlacePage key={id} id={id} />
  return <PlacesList />
}

function NotHere() {
  usePageTitle(AREA.backups)
  return (
    <EmptyState
      title="There is no such place for backups"
      description="It may have been removed."
      action={<a href={hrefFor('backups')}>Go to {AREA.backups}</a>}
    />
  )
}

// What is in a backup and what is not, for the top of the page.
function WhatIsBackedUp({ status }: { status: BackupStatus }) {
  return (
    <p className="muted backups-what">
      A backup holds the sites with their entries, the people who sign in, the settings, the key that opens saved passwords,
      and the images and files kept in the data directory. It is locked with the recovery key before it leaves this server.
      {status.external_media > 0
        ? ` ${status.external_media === 1 ? 'One image or file is' : `${status.external_media.toLocaleString('en')} images and files are`} kept on another storage and not part of backups: they stay where they are.`
        : ''}
    </p>
  )
}

function PlacesList() {
  const status = useQuery({ queryKey: backupsKey, queryFn: backupStatus, refetchInterval: (q) => statusPoll(q.state.data) })
  const run = useMutation({ mutationFn: backUpNow, meta: { errorToast: true } })
  const remove = useMutation({ mutationFn: removePlace, meta: { errorToast: true } })
  const showKey = useMutation({ mutationFn: recoveryKey, gcTime: 0, meta: { errorToast: true } })
  const [shownKey, setShownKey] = useState<string | null>(null)
  usePageTitle(AREA.backups)

  async function runOne(place: Place) {
    if (await wentThrough(run.mutateAsync(place.id))) toast.success(`A backup to ${place.name} has started.`)
  }

  async function removeOne(place: Place) {
    const yes = await confirm({
      title: `Remove ${place.name}?`,
      description: 'No more backups go there. The backups already there stay; add the place again to use them.',
      confirmLabel: 'Remove place',
      cancelLabel: 'Cancel',
    })
    if (!yes) return
    if (await wentThrough(remove.mutateAsync(place.id))) toast.success(`${place.name} was removed.`)
  }

  async function openKey() {
    try {
      setShownKey(await showKey.mutateAsync())
    } catch {
      // The toast says why.
    }
  }

  return (
    <>
      <PageHeader
        title={AREA.backups}
        description="Copies of everything in OwnCMS, kept elsewhere: made on a schedule or when you ask, and restored on the server's command line."
        actions={
          <Button data-variant="solid" render={<a href={hrefFor('backups', 'new')} />}>
            {ADD.backup}
          </Button>
        }
      />
      {status.status === 'pending' ? <LoadingState label="Loading the backups…" /> : null}
      {status.status === 'error' ? (
        <ErrorState title="Couldn't load the backups" message={errorMessage(status.error)} onRetry={() => status.refetch()} />
      ) : null}
      {status.status === 'success' ? (
        <>
          {status.data.recovery_key_unconfirmed ? (
            <div className="notice backups-key-notice" role="status">
              <p>Nobody has confirmed yet that the recovery key is kept safe. Without it the backups cannot be restored.</p>
              <Button disabled={showKey.isPending} onClick={() => void openKey()}>
                Show recovery key
              </Button>
            </div>
          ) : null}
          <WhatIsBackedUp status={status.data} />
          {status.data.targets.length === 0 ? (
            <EmptyState
              title="No backups yet"
              description="Add a place for backups: a bucket in object storage, a server you reach over SFTP, or a folder on another disk of this server."
              action={
                <Button data-variant="solid" render={<a href={hrefFor('backups', 'new')} />}>
                  {ADD.backup}
                </Button>
              }
            />
          ) : (
            <Section title="Places for backups">
              <ul className="record-list" aria-label="Places for backups">
                {status.data.targets.map((place) => {
                  const last = lastRunText(place)
                  return (
                    <li className="record-row" key={place.id}>
                      <div className="record-main">
                        <h3 className="record-title">
                          <a href={hrefFor('backups', place.id)}>{place.name}</a>
                        </h3>
                        <p className="backups-last">
                          <StatusBadge tone={last.tone}>{last.text}</StatusBadge>
                        </p>
                        <ul className="record-facts">
                          <li>{KIND_LABEL[place.settings.kind]}</li>
                          <li className="backups-where">{whereText(place.settings)}</li>
                          <li>
                            {scheduleText(place.schedule.times)}
                            {place.next_run ? `, next ${formatDateTime(place.next_run)}` : ''}
                          </li>
                        </ul>
                      </div>
                      <RowActions
                        subject={place.name}
                        more={[
                          { id: 'show', label: 'Show runs and backups', href: hrefFor('backups', place.id) },
                          { id: 'connection', label: 'Change connection', href: hrefFor('backups', place.id, 'connection') },
                          { id: 'remove', label: 'Remove', destructive: true, onSelect: () => removeOne(place) },
                        ]}
                      >
                        <Button disabled={run.isPending || place.running !== null || place.requested} onClick={() => void runOne(place)}>
                          Back up now<span className="visually-hidden"> to {place.name}</span>
                        </Button>
                      </RowActions>
                    </li>
                  )
                })}
              </ul>
            </Section>
          )}
          <p className="muted">
            How to restore a backup, and what it holds:{' '}
            <a href={guideHref('Backups')} target="_blank" rel="noreferrer noopener">
              the guide to backups<span className="visually-hidden"> (opens in a new tab)</span>
            </a>
            .
          </p>
        </>
      ) : null}
      <RecoveryKeyDialog recoveryKey={shownKey} onClose={() => setShownKey(null)} />
    </>
  )
}
