import { accountModule } from './account/index.ts'
import { activityModule } from './activity/index.ts'
import { peopleModule } from './people/index.ts'
import { sitesModule } from './sites/index.ts'
import { tokensModule } from './tokens/index.ts'
import type { PanelModule } from './types.ts'

// The order is the order of the entries in the sidebar.
export const modules: PanelModule[] = [sitesModule, tokensModule, peopleModule, activityModule, accountModule]
