import { confirm } from '@ui-sdk/react/alert-dialog'
import { Button } from '@ui-sdk/react/button'
import { toast } from '@ui-sdk/react/toast'
import { useState } from 'react'
import { errorMessage } from '../../shared/api/index.ts'
import { ADD, AREA } from '../../shared/areas/index.ts'
import { usePageTitle } from '../../shared/hooks/index.ts'
import { useMutation, useQuery, wentThrough } from '../../shared/query/index.ts'
import { hrefFor } from '../../shared/routing/index.ts'
import { EmptyState, ErrorState, LoadingState, PageHeader, RowActions, Section, StatusBadge } from '../../shared/ui/index.ts'
import type { ModuleProps } from '../types.ts'
import { checkStorage, listStorages, removeStorage, storagesKey, chooseForNewFiles } from './api.ts'
import { countText, KIND_LABEL, removeBlocked, whereText } from './rules.ts'
import { StorageForm } from './StorageForm.tsx'
import type { Storage } from './types.ts'
import './storage.css'

// #/storage lists the places, #/storage/new adds one, #/storage/<id> changes one.
export function StoragePage({ segments }: ModuleProps) {
  const [id, ...rest] = segments
  if (rest.length > 0) return <NotHere />
  if (id === 'new') return <StorageForm id={null} />
  if (id) return id === 'local' ? <NotHere /> : <StorageForm id={id} />
  return <StorageList />
}

function NotHere() {
  usePageTitle(AREA.storage)
  return (
    <EmptyState
      title="There is no such place"
      description="It may have been removed."
      action={<a href={hrefFor('storage')}>Go to {AREA.storage}</a>}
    />
  )
}

function StorageList() {
  const storages = useQuery({ queryKey: storagesKey, queryFn: listStorages })
  const choose = useMutation({ mutationFn: chooseForNewFiles, meta: { errorToast: true } })
  const remove = useMutation({ mutationFn: removeStorage, meta: { errorToast: true } })
  const check = useMutation({ mutationFn: checkStorage, meta: { changesNoData: true } })
  const [checking, setChecking] = useState<string | null>(null)
  usePageTitle(AREA.storage)

  async function chooseOne(storage: Storage) {
    if (await wentThrough(choose.mutateAsync(storage.id))) {
      toast.success(`New images and files now go to ${storage.name}.`)
    }
  }

  async function checkOne(storage: Storage) {
    setChecking(storage.id)
    try {
      await check.mutateAsync(storage.id)
      toast.success(`${storage.name} works: OwnCMS can keep and read files there.`)
    } catch (error) {
      toast.error(errorMessage(error))
    } finally {
      setChecking(null)
    }
  }

  async function removeOne(storage: Storage) {
    const blocked = removeBlocked(storage)
    if (blocked) {
      toast.info(`${storage.name} can't be removed. ${blocked}`)
      return
    }
    const yes = await confirm({
      title: `Remove ${storage.name}?`,
      description: 'OwnCMS forgets this place and its keys. Nothing is deleted there.',
      confirmLabel: 'Remove place',
      cancelLabel: 'Cancel',
    })
    if (!yes) return
    if (await wentThrough(remove.mutateAsync(storage.id))) toast.success(`${storage.name} was removed.`)
  }

  return (
    <>
      <PageHeader
        title={AREA.storage}
        description="Images and files are kept in the data directory unless you choose another place. New uploads go to the place you choose; those already uploaded stay where they are, nothing is moved."
        actions={
          <Button data-variant="solid" render={<a href={hrefFor('storage', 'new')} />}>
            {ADD.storage}
          </Button>
        }
      />
      {storages.status === 'pending' ? <LoadingState label="Loading the places…" /> : null}
      {storages.status === 'error' ? (
        <ErrorState title="Couldn't load the places" message={errorMessage(storages.error)} onRetry={() => storages.refetch()} />
      ) : null}
      {storages.status === 'success' ? (
        <Section title="Where images and files are kept">
          <ul className="record-list" aria-label="Places for images and files">
            {storages.data.map((storage) => (
              <li className="record-row" key={storage.id}>
                <div className="record-main">
                  <h3 className="record-title">
                    {storage.name}{' '}
                    {storage.current ? <StatusBadge tone="positive">New uploads go here</StatusBadge> : null}
                  </h3>
                  <ul className="record-facts">
                    {storage.id === 'local' ? null : <li>{KIND_LABEL[storage.settings.kind]}</li>}
                    <li className="storage-where">{whereText(storage.settings)}</li>
                    <li>{countText(storage.media)}</li>
                  </ul>
                </div>
                <RowActions
                  subject={storage.name}
                  more={[
                    ...(storage.id === 'local'
                      ? []
                      : [{ id: 'change', label: 'Change', href: hrefFor('storage', storage.id) }]),
                    ...(storage.id === 'local'
                      ? []
                      : [{ id: 'remove', label: 'Remove', destructive: true, onSelect: () => removeOne(storage) }]),
                  ]}
                >
                  {storage.current ? null : (
                    <Button disabled={choose.isPending} onClick={() => void chooseOne(storage)}>
                      Use for new files<span className="visually-hidden"> ({storage.name})</span>
                    </Button>
                  )}
                  <Button disabled={checking !== null} onClick={() => void checkOne(storage)}>
                    {checking === storage.id ? 'Checking…' : 'Check'}
                    <span className="visually-hidden"> {storage.name}</span>
                  </Button>
                </RowActions>
              </li>
            ))}
          </ul>
        </Section>
      ) : null}
    </>
  )
}
