import { toast } from '@ui-sdk/react/toast'
import { problemText } from './rules.ts'
import type { Delivery } from './types.ts'

// After a test event: how it went, as a toast.
export function announceTest(name: string, d: Delivery) {
  if (d.state === 'delivered') toast.success(`${name} received the test event (${d.status_code}).`)
  else toast.error(`${name} did not take the test event. ${problemText(d)}`)
}
