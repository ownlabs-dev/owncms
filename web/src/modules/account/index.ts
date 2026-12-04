import { ShieldIcon } from '../../shared/ui/index.ts'
import type { PanelModule } from '../types.ts'

// #/account/...: the signed-in person's own settings, reached from the account menu, open to everyone who
// signs in (administrators and editors, on all sites or some). It has no entry in the sidebar.
export const accountModule: PanelModule = {
  id: 'account',
  label: 'Your account',
  basePath: '/account',
  icon: ShieldIcon,
  hidden: true,
  page: () => import('./AccountPage.tsx').then((page) => page.AccountPage),
}

export const TWO_FACTOR_SEGMENTS = ['account', 'two-factor'] as const
