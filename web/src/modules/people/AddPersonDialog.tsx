import { Button } from '@ui-sdk/react/button'
import { DialogClose } from '@ui-sdk/react/dialog'
import { Field, FieldDescription, FieldError, FieldLabel } from '@ui-sdk/react/field'
import { Input } from '@ui-sdk/react/input'
import { useState, type FormEvent } from 'react'
import { errorMessage } from '../../shared/api/index.ts'
import { ADD } from '../../shared/areas/index.ts'
import { validateEmail, validatePassword } from '../../shared/session/index.ts'
import { FormDialog } from '../../shared/ui/index.ts'
import { AccessChoice } from './AccessChoice.tsx'
import { accessProblem } from './access.ts'
import type { Access } from './api.ts'
import { PasswordToPass } from './PasswordToPass.tsx'

type Errors = { email?: string; password?: string; access?: string; form?: string }

export type NewPerson = { email: string; password: string; access: Access }

function AddPersonForm({ onSubmit }: { onSubmit: (person: NewPerson) => Promise<void> }) {
  const [email, setEmail] = useState('')
  const [password, setPassword] = useState('')
  const [access, setAccess] = useState<Access>({ role: 'editor', all_sites: true, sites: [] })
  const [errors, setErrors] = useState<Errors>({})
  const [busy, setBusy] = useState(false)

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const found: Errors = {}
    const emailError = validateEmail(email)
    if (emailError) found.email = emailError
    const passwordError = validatePassword(password)
    if (passwordError) found.password = passwordError
    const problem = accessProblem(access)
    if (problem) found.access = problem
    if (found.email || found.password || found.access) {
      setErrors(found)
      return
    }
    setErrors({})
    setBusy(true)
    try {
      await onSubmit({ email: email.trim(), password, access })
    } catch (error) {
      setErrors({ form: errorMessage(error) })
      setBusy(false)
    }
  }

  return (
    <form className="form" onSubmit={submit} noValidate>
      <Field name="email" invalid={errors.email ? true : undefined}>
        <FieldLabel>E-mail address</FieldLabel>
        <Input
          type="email"
          value={email}
          autoComplete="off"
          autoCapitalize="none"
          spellCheck={false}
          autoFocus
          onValueChange={(value) => {
            setEmail(value)
            setErrors((current) => ({ ...current, email: undefined, form: undefined }))
          }}
        />
        <FieldDescription>They sign in with this.</FieldDescription>
        {errors.email ? <FieldError match>{errors.email}</FieldError> : null}
      </Field>
      <PasswordToPass
        label="First password"
        value={password}
        error={errors.password}
        onValueChange={(value) => {
          setPassword(value)
          setErrors((current) => ({ ...current, password: undefined, form: undefined }))
        }}
      />
      <AccessChoice
        value={access}
        error={errors.access}
        disabled={busy}
        onChange={(next) => {
          setAccess(next)
          setErrors((current) => ({ ...current, access: undefined, form: undefined }))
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
          {busy ? 'Adding…' : ADD.person}
        </Button>
      </div>
    </form>
  )
}

export function AddPersonDialog({
  open,
  onOpenChange,
  onSubmit,
}: {
  open: boolean
  onOpenChange: (open: boolean) => void
  onSubmit: (person: NewPerson) => Promise<void>
}) {
  return (
    <FormDialog
      open={open}
      onOpenChange={onOpenChange}
      title={ADD.person}
      description="Someone who signs in here to work on all sites or only on some."
    >
      <AddPersonForm onSubmit={onSubmit} />
    </FormDialog>
  )
}
