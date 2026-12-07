// A site's webhooks as the server sends them (internal/control/webhooks.go).

export type WebhookEvent = 'entry.publish' | 'entry.unpublish' | 'entry.archive' | 'entry.delete' | 'entry.restore'

// "pending": will be sent or tried again (next_attempt_at), "delivered", "failed": given up.
export type DeliveryState = 'pending' | 'delivered' | 'failed'

export type Delivery = {
  id: string
  event_id: string
  event: WebhookEvent | 'test'
  state: DeliveryState
  attempts: number
  created_at: string
  last_attempt_at: string | null
  next_attempt_at: string | null
  // 0: the receiver did not answer.
  status_code: number
  // The start of the receiver's answer.
  response: string
  duration_ms: number
  error: string
}

export type Webhook = {
  id: string
  name: string
  url: string
  events: WebhookEvent[]
  // Content types whose entries count; empty: all.
  types: string[]
  enabled: boolean
  // Names of the extra headers sent with every call; their values are never sent back.
  headers: string[]
  version: number
  created_at: string
  created_by: string
  updated_at: string
  last_delivery: Delivery | null
}

// A webhook just made, or with a new secret: `secret` is shown this once.
export type WebhookWithSecret = Webhook & { secret: string }

export type WebhookInput = {
  name: string
  url: string
  events: WebhookEvent[]
  types: string[]
  enabled: boolean
  // The complete list; a header without a value keeps its saved value.
  headers?: WebhookHeader[]
}

export type WebhookHeader = { name: string; value?: string }
