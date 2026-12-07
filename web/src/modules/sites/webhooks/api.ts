import { encodeSegment, request } from '../../../shared/api/index.ts'
import type { Delivery, Webhook, WebhookInput, WebhookWithSecret } from './types.ts'

const hooksPath = (siteId: string) => `/sites/${encodeSegment(siteId)}/webhooks`
const hookPath = (siteId: string, id: string) => `${hooksPath(siteId)}/${encodeSegment(id)}`

export const webhooksKey = (siteId: string) => ['sites', siteId, 'webhooks'] as const
export const deliveriesKey = (siteId: string, id: string) => ['sites', siteId, 'webhooks', id, 'deliveries'] as const

export async function listWebhooks(siteId: string): Promise<Webhook[]> {
  return (await request<Webhook[] | null>(hooksPath(siteId))) ?? []
}

export async function listDeliveries(siteId: string, id: string): Promise<Delivery[]> {
  return (await request<Delivery[] | null>(`${hookPath(siteId, id)}/deliveries`)) ?? []
}

export const createWebhook = ({ siteId, ...input }: WebhookInput & { siteId: string }) =>
  request<WebhookWithSecret>(hooksPath(siteId), { method: 'POST', body: input })

export const updateWebhook = ({ siteId, id, ...change }: Partial<WebhookInput> & { siteId: string; id: string; version: number }) =>
  request<Webhook>(hookPath(siteId, id), { method: 'PATCH', body: change })

export const deleteWebhook = ({ siteId, id }: { siteId: string; id: string }) =>
  request<void>(hookPath(siteId, id), { method: 'DELETE' })

export const newWebhookSecret = ({ siteId, id }: { siteId: string; id: string }) =>
  request<WebhookWithSecret>(`${hookPath(siteId, id)}/secret`, { method: 'POST' })

export const sendTestEvent = ({ siteId, id }: { siteId: string; id: string }) =>
  request<Delivery>(`${hookPath(siteId, id)}/test`, { method: 'POST' })

export const sendAgain = ({ siteId, id, delivery }: { siteId: string; id: string; delivery: string }) =>
  request<Delivery>(`${hookPath(siteId, id)}/deliveries/${encodeSegment(delivery)}/redeliver`, { method: 'POST' })
