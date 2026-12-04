import type { ModuleProps } from '../types.ts'
import { NotFoundPage } from './NotFoundPage.tsx'
import { TwoFactorPage } from './TwoFactorPage.tsx'

// The pages below #/account: for now only two-factor sign-in.
export function AccountPage({ segments }: ModuleProps) {
  if (segments.length === 1 && segments[0] === 'two-factor') return <TwoFactorPage />
  return <NotFoundPage />
}
