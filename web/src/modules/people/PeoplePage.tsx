import { confirm } from '@ui-sdk/react/alert-dialog'
import { Button } from '@ui-sdk/react/button'
import { toast } from '@ui-sdk/react/toast'
import { useState } from 'react'
import { errorMessage } from '../../shared/api/index.ts'
import { ADD, AREA } from '../../shared/areas/index.ts'
import { formatDate, isoTimestamp } from '../../shared/format/index.ts'
import { usePageTitle } from '../../shared/hooks/index.ts'
import { useMutation, useQuery, wentThrough } from '../../shared/query/index.ts'
import { useSession, type User } from '../../shared/session/index.ts'
import { ErrorState, LoadingState, PageHeader, RowActions, Section, StatusBadge } from '../../shared/ui/index.ts'
import { AccessDialog } from './AccessDialog.tsx'
import { AddPersonDialog, type NewPerson } from './AddPersonDialog.tsx'
import { accessText } from './access.ts'
import {
  addPerson,
  listPeople,
  listSiteChoices,
  peopleKey,
  removePerson,
  setAccess,
  setPassword,
  siteChoicesKey,
  type Access,
} from './api.ts'
import { PasswordDialog } from './PasswordDialog.tsx'
import './people.css'

export function PeoplePage() {
  const { user: me } = useSession()
  const people = useQuery({ queryKey: peopleKey, queryFn: listPeople })
  const sites = useQuery({ queryKey: siteChoicesKey, queryFn: listSiteChoices })
  const [adding, setAdding] = useState(false)
  const [changing, setChanging] = useState<User | null>(null)
  const [newPassword, setNewPassword] = useState<User | null>(null)
  // Passwords pass through these: not kept after the change (gcTime 0).
  const add = useMutation({ mutationFn: addPerson, gcTime: 0 })
  const change = useMutation({ mutationFn: setAccess })
  const password = useMutation({ mutationFn: setPassword, gcTime: 0 })
  const remove = useMutation({ mutationFn: removePerson, meta: { errorToast: true } })
  usePageTitle(AREA.people)
  const siteList = sites.data ?? []

  async function addOne(input: NewPerson) {
    await add.mutateAsync(input)
    setAdding(false)
    toast.success(`${input.email} can sign in now. Pass the password on to them.`)
  }

  async function changeOne(person: User, access: Access) {
    const next = await change.mutateAsync({ id: person.id, access })
    setChanging(null)
    toast.success(`${person.email}: ${accessText(next, siteList)}.`)
  }

  async function setOne(person: User, value: string) {
    await password.mutateAsync({ id: person.id, password: value })
    setNewPassword(null)
    toast.success(`${person.email} has a new password. Pass it on to them.`)
  }

  async function removeOne(person: User) {
    const yes = await confirm({
      title: `Remove ${person.email}?`,
      description: `${person.email} can no longer sign in here and is signed out everywhere. Their access tokens stop working. What they wrote stays.`,
      confirmLabel: 'Remove person',
      cancelLabel: 'Cancel',
    })
    if (!yes) return
    if (await wentThrough(remove.mutateAsync(person.id))) toast.success(`${person.email} was removed.`)
  }

  return (
    <>
      <PageHeader
        title={AREA.people}
        description="Everyone who can sign in here: administrators and editors, for all sites or only some."
        actions={
          <Button data-variant="solid" onClick={() => setAdding(true)}>
            {ADD.person}
          </Button>
        }
      />
      {people.status === 'pending' ? <LoadingState label="Loading people…" /> : null}
      {people.status === 'error' ? (
        <ErrorState title="Couldn't load the people" message={errorMessage(people.error)} onRetry={() => people.refetch()} />
      ) : null}
      {people.status === 'success' ? (
        <Section title="Who can sign in">
          <ul className="record-list" aria-label={AREA.people}>
            {people.data.map((person) => {
              const self = person.id === me.id
              return (
                <li className="record-row" key={person.id}>
                  <div className="record-main">
                    <h3 className="record-title record-email">
                      {person.email} {self ? <StatusBadge tone="neutral">You</StatusBadge> : null}
                    </h3>
                    <ul className="record-facts">
                      <li>{accessText(person, siteList)}</li>
                      <li>
                        Since <time dateTime={isoTimestamp(person.created_at)}>{formatDate(person.created_at)}</time>
                      </li>
                      <li>{person.two_factor ? 'Signs in with a code from an app' : 'Signs in with a password alone'}</li>
                      {person.password_change ? <li>Hasn't chosen their own password yet</li> : null}
                    </ul>
                  </div>
                  {self ? null : (
                    <div className="record-actions">
                      <RowActions
                        subject={person.email}
                        more={[
                          { id: 'password', label: 'Set a new password', onSelect: () => setNewPassword(person) },
                          { id: 'remove', label: 'Remove', destructive: true, onSelect: () => removeOne(person) },
                        ]}
                      >
                        <Button onClick={() => setChanging(person)}>
                          Change role and sites<span className="visually-hidden"> of {person.email}</span>
                        </Button>
                      </RowActions>
                    </div>
                  )}
                </li>
              )
            })}
          </ul>
        </Section>
      ) : null}
      <AddPersonDialog open={adding} onOpenChange={setAdding} onSubmit={addOne} />
      <AccessDialog person={changing} onOpenChange={(open) => (open ? null : setChanging(null))} onSubmit={changeOne} />
      <PasswordDialog person={newPassword} onOpenChange={(open) => (open ? null : setNewPassword(null))} onSubmit={setOne} />
    </>
  )
}
