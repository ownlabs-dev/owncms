import { Button } from '@ui-sdk/react/button'
import { toast } from '@ui-sdk/react/toast'
import { errorMessage } from '../../../shared/api/index.ts'
import { formatDateTime, isoTimestamp } from '../../../shared/format/index.ts'
import { useMutation, useQuery } from '../../../shared/query/index.ts'
import { ErrorState, LoadingState, RowActions, Section, StatusBadge } from '../../../shared/ui/index.ts'
import { siteHref } from '../rules.ts'
import type { Site } from '../types.ts'
import { listWebhooks, sendTestEvent, webhooksKey } from './api.ts'
import { announceTest } from './announce.ts'
import { addressHost, deliveryOutcome, eventLabel } from './rules.ts'
import type { Webhook } from './types.ts'

function Row({ site, hook }: { site: Site; hook: Webhook }) {
  const test = useMutation({ mutationFn: sendTestEvent })
  const last = hook.last_delivery
  async function sendTest() {
    try {
      announceTest(hook.name, await test.mutateAsync({ siteId: site.id, id: hook.id }))
    } catch (error) {
      toast.error(errorMessage(error))
    }
  }
  return (
    <li className="record-row">
      <div className="record-main">
        <h3 className="record-title">
          <a href={siteHref(site.key, 'settings', 'webhooks', hook.id)}>{hook.name}</a>{' '}
          {hook.enabled ? null : <StatusBadge tone="neutral">Off</StatusBadge>}
        </h3>
        <ul className="record-facts">
          <li className="webhook-address">{addressHost(hook.url)}</li>
          <li>{hook.events.map(eventLabel).join(', ')}</li>
          {last ? (
            <li>
              {eventLabel(last.event)} <time dateTime={isoTimestamp(last.created_at)}>{formatDateTime(last.created_at)}</time>:{' '}
              {deliveryOutcome(last).text}
            </li>
          ) : (
            <li>Nothing sent yet</li>
          )}
        </ul>
      </div>
      <RowActions subject={hook.name} more={[{ id: 'open', label: 'Change', href: siteHref(site.key, 'settings', 'webhooks', hook.id) }]}>
        <Button disabled={test.isPending} onClick={() => void sendTest()}>
          {test.isPending ? 'Sending…' : 'Send test event'}
          <span className="visually-hidden"> to {hook.name}</span>
        </Button>
      </RowActions>
    </li>
  )
}

// The webhooks on a site's settings page.
export function WebhooksSection({ site }: { site: Site }) {
  const hooks = useQuery({ queryKey: webhooksKey(site.id), queryFn: () => listWebhooks(site.id) })
  return (
    <Section
      title="Webhooks"
      description="Addresses OwnCMS calls when entries are published, unpublished or deleted, for example to rebuild your website."
      actions={
        <Button data-variant="solid" render={<a href={siteHref(site.key, 'settings', 'webhooks', 'new')} />}>
          Add webhook
        </Button>
      }
    >
      {hooks.status === 'pending' ? <LoadingState label="Loading the webhooks…" /> : null}
      {hooks.status === 'error' ? (
        <ErrorState title="Couldn't load the webhooks" message={errorMessage(hooks.error)} onRetry={() => hooks.refetch()} />
      ) : null}
      {hooks.status === 'success' && hooks.data.length === 0 ? <p className="muted">No webhooks yet.</p> : null}
      {hooks.status === 'success' && hooks.data.length > 0 ? (
        <ul className="record-list" aria-label="Webhooks">
          {hooks.data.map((hook) => (
            <Row key={hook.id} site={site} hook={hook} />
          ))}
        </ul>
      ) : null}
    </Section>
  )
}
