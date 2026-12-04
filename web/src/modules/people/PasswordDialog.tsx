import { Button } from '@ui-sdk/react/button'
import { DialogClose } from '@ui-sdk/react/dialog'
import { useState, type FormEvent } from 'react'
import { errorMessage } from '../../shared/api/index.ts'
import { validatePassword, type User } from '../../shared/session/index.ts'
import { FormDialog } from '../../shared/ui/index.ts'
import { PasswordToPass } from './PasswordToPass.tsx'

function PasswordForm({ onSubmit }: { onSubmit: (password: string) => Promise<void> }) {
  const [password, setPassword] = useState('')
  const [errors, setErrors] = useState<{ password?: string; form?: string }>({})
  const [busy, setBusy] = useState(false)

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const problem = validatePassword(password)
    if (problem) {
      setErrors({ password: problem })
      return
    }
    setErrors({})
    setBusy(true)
    try {
      await onSubmit(password)
    } catch (failure) {
      setErrors({ form: errorMessage(failure) })
      setBusy(false)
    }
  }

  return (
    <form className="form" onSubmit={submit} noValidate>
      <PasswordToPass
        label="New password"
        value={password}
        error={errors.password}
        autoFocus
        onValueChange={(value) => {
          setPassword(value)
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
          {busy ? 'Saving…' : 'Set password'}
        </Button>
      </div>
    </form>
  )
}

// Gives another person a new password to pass on, for one who forgot theirs.
export function PasswordDialog({
  person,
  onOpenChange,
  onSubmit,
}: {
  person: User | null
  onOpenChange: (open: boolean) => void
  onSubmit: (person: User, password: string) => Promise<void>
}) {
  return (
    <FormDialog
      open={person !== null}
      onOpenChange={onOpenChange}
      title={person ? `New password for ${person.email}` : 'New password'}
      description={
        person?.two_factor
          ? 'They are signed out everywhere, the code from their app is no longer asked for, and they choose their own password when they sign in with this one. Their access tokens keep working.'
          : 'They are signed out everywhere and choose their own password when they sign in with this one. Their access tokens keep working.'
      }
    >
      {person ? <PasswordForm key={person.id} onSubmit={(password) => onSubmit(person, password)} /> : null}
    </FormDialog>
  )
}
