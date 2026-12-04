import { Button } from '@ui-sdk/react/button'
import { useState, type FormEvent } from 'react'
import { errorMessage } from '../shared/api/index.ts'
import { usePageTitle } from '../shared/hooks/index.ts'
import { useMutation } from '../shared/query/index.ts'
import {
  changePassword,
  loadSession,
  PASSWORD_MIN,
  signOutNow,
  validatePasswordPair,
  type User,
} from '../shared/session/index.ts'
import { PasswordField } from '../shared/ui/index.ts'
import { Brand } from './Brand.tsx'

type Errors = { current?: string; password?: string; repeat?: string; form?: string }

// An administrator set this person's password (when adding them, or again later). Before anything else they
// choose their own; the server refuses everything else until then.
export function PasswordChangeScreen({ user }: { user: User }) {
  const [current, setCurrent] = useState('')
  const [password, setPassword] = useState('')
  const [repeat, setRepeat] = useState('')
  const [errors, setErrors] = useState<Errors>({})
  const [busy, setBusy] = useState(false)
  const save = useMutation({
    mutationFn: (input: { current: string; password: string }) => changePassword(input.current, input.password),
  })
  const signOut = useMutation({ mutationFn: signOutNow, meta: { errorToast: true, changesNoData: true } })
  usePageTitle('Choose your password')

  function clear(field: keyof Errors) {
    setErrors((existing) => ({ ...existing, [field]: undefined, form: undefined }))
  }

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const next: Errors = { ...validatePasswordPair(password, repeat) }
    if (!current) next.current = 'Enter the password you were given.'
    else if (password && password === current) next.password = 'Choose a password other than the one you were given.'
    if (next.current || next.password || next.repeat) {
      setErrors(next)
      return
    }
    setErrors({})
    setBusy(true)
    try {
      await save.mutateAsync({ current, password })
      await loadSession()
    } catch (caught) {
      setErrors({ form: errorMessage(caught) })
      setBusy(false)
    }
  }

  return (
    <div className="gate">
      <form className="gate-card" onSubmit={submit} noValidate>
        <div className="gate-head">
          <Brand />
          <h1>Choose your password</h1>
          <p className="muted">
            An administrator set the password you signed in with as {user.email}. Choose your own before you
            continue; only you will know it.
          </p>
        </div>
        <div className="form">
          <PasswordField
            name="current"
            label="Password you were given"
            autoComplete="current-password"
            value={current}
            error={errors.current}
            autoFocus
            onValueChange={(value) => {
              setCurrent(value)
              clear('current')
            }}
          />
          <PasswordField
            name="new"
            label="Your new password"
            autoComplete="new-password"
            value={password}
            description={`At least ${PASSWORD_MIN} characters.`}
            error={errors.password}
            onValueChange={(value) => {
              setPassword(value)
              clear('password')
            }}
          />
          <PasswordField
            name="repeat"
            label="Repeat your new password"
            autoComplete="new-password"
            value={repeat}
            error={errors.repeat}
            onValueChange={(value) => {
              setRepeat(value)
              clear('repeat')
            }}
          />
          {errors.form ? (
            <p className="form-error" role="alert">
              {errors.form}
            </p>
          ) : null}
          <Button type="submit" data-variant="solid" disabled={busy}>
            {busy ? 'Saving…' : 'Save and continue'}
          </Button>
        </div>
        <p className="gate-foot">
          <button type="button" className="link-button" disabled={busy} onClick={() => void signOut.mutateAsync()}>
            Sign out
          </button>
        </p>
      </form>
    </div>
  )
}
