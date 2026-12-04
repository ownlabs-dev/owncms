import { Button } from '@ui-sdk/react/button'
import { PASSWORD_MIN } from '../../shared/session/index.ts'
import { PasswordField } from '../../shared/ui/index.ts'
import { makePassword } from './access.ts'

// A password the administrator passes on, typed or made here. The person chooses their own at the next
// sign-in.
export function PasswordToPass({
  label,
  value,
  error,
  autoFocus,
  onValueChange,
}: {
  label: string
  value: string
  error?: string
  autoFocus?: boolean
  onValueChange: (value: string) => void
}) {
  return (
    <div className="password-to-pass">
      <PasswordField
        name="password"
        label={label}
        autoComplete="new-password"
        value={value}
        description={`At least ${PASSWORD_MIN} characters. Pass it on to them; they choose their own when they first sign in.`}
        error={error}
        autoFocus={autoFocus}
        onValueChange={onValueChange}
      />
      <Button type="button" onClick={() => onValueChange(makePassword())}>
        Make one
      </Button>
    </div>
  )
}
