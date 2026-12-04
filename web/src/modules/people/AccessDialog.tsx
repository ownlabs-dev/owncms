import { Button } from '@ui-sdk/react/button'
import { DialogClose } from '@ui-sdk/react/dialog'
import { useState, type FormEvent } from 'react'
import { errorMessage } from '../../shared/api/index.ts'
import type { User } from '../../shared/session/index.ts'
import { FormDialog } from '../../shared/ui/index.ts'
import { AccessChoice } from './AccessChoice.tsx'
import { accessProblem } from './access.ts'
import type { Access } from './api.ts'

function AccessForm({ person, onSubmit }: { person: User; onSubmit: (access: Access) => Promise<void> }) {
  const [access, setAccess] = useState<Access>({ role: person.role, all_sites: person.all_sites, sites: person.sites })
  const [errors, setErrors] = useState<{ access?: string; form?: string }>({})
  const [busy, setBusy] = useState(false)

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const problem = accessProblem(access)
    if (problem) {
      setErrors({ access: problem })
      return
    }
    setErrors({})
    setBusy(true)
    try {
      await onSubmit(access)
    } catch (failure) {
      setErrors({ form: errorMessage(failure) })
      setBusy(false)
    }
  }

  return (
    <form className="form" onSubmit={submit} noValidate>
      <AccessChoice
        value={access}
        error={errors.access}
        disabled={busy}
        onChange={(next) => {
          setAccess(next)
          setErrors({})
        }}
      />
      {errors.form ? (
        <p className="form-error" role="alert">
          {errors.form}
        </p>
      ) : null}
      <div className="form-actions">
        <DialogClose disabled={busy}>Cancel</DialogClose>
        <Button type="submit" data-variant="solid" disabled={busy}>
          {busy ? 'Saving…' : 'Save'}
        </Button>
      </div>
    </form>
  )
}

// Changes another person's role and sites; it applies to them at once.
export function AccessDialog({
  person,
  onOpenChange,
  onSubmit,
}: {
  person: User | null
  onOpenChange: (open: boolean) => void
  onSubmit: (person: User, access: Access) => Promise<void>
}) {
  return (
    <FormDialog
      open={person !== null}
      onOpenChange={onOpenChange}
      title={person ? `What ${person.email} may do` : 'What they may do'}
      description="The change applies at once, also to their access tokens."
    >
      {person ? <AccessForm key={person.id} person={person} onSubmit={(access) => onSubmit(person, access)} /> : null}
    </FormDialog>
  )
}
