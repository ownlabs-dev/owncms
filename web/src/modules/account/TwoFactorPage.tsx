import { errorMessage } from '../../shared/api/index.ts'
import { usePageTitle } from '../../shared/hooks/index.ts'
import {
  codeErrorMessage,
  disableTwoFactor,
  enableTwoFactor,
  newBackupCodes,
  startTwoFactor,
  twoFactorKey,
  twoFactorStatus,
} from '../../shared/session/index.ts'
import { TwoFactorSettings, type TwoFactorApi } from '../../shared/twofactor/index.ts'
import { PageHeader } from '../../shared/ui/index.ts'

const TITLE = 'Two-factor sign-in'

const api: TwoFactorApi = {
  queryKey: twoFactorKey,
  status: twoFactorStatus,
  start: startTwoFactor,
  enable: enableTwoFactor,
  disable: disableTwoFactor,
  newBackupCodes,
  errorMessage,
  codeErrorMessage,
}

// #/account/two-factor: the signed-in person turns two-factor sign-in on or off and makes new backup codes.
export function TwoFactorPage() {
  usePageTitle(TITLE)
  return (
    <>
      <PageHeader
        title={TITLE}
        description="After your password, OwnCMS also asks for a code from an app on your phone. Someone who learns your password still can't sign in. AI assistants with your access tokens are not affected."
      />
      <TwoFactorSettings api={api} />
    </>
  )
}
