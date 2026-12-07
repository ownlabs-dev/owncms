import { confirm } from '@ui-sdk/react/alert-dialog'
import { Button } from '@ui-sdk/react/button'
import { Checkbox, CheckboxIndicator } from '@ui-sdk/react/checkbox'
import { Field, FieldDescription, FieldError, FieldLabel } from '@ui-sdk/react/field'
import { Input } from '@ui-sdk/react/input'
import { Radio, RadioGroup, RadioIndicator } from '@ui-sdk/react/radio'
import { Switch, SwitchThumb } from '@ui-sdk/react/switch'
import { toast } from '@ui-sdk/react/toast'
import { useState, type FormEvent, type ReactNode } from 'react'
import { ApiError, errorMessage } from '../../../shared/api/index.ts'
import { formatDateTime, isoTimestamp } from '../../../shared/format/index.ts'
import { usePageTitle } from '../../../shared/hooks/index.ts'
import { useMutation, useQuery, wentThrough } from '../../../shared/query/index.ts'
import { guideHref, navigateTo } from '../../../shared/routing/index.ts'
import { ArrowLeftIcon, EmptyState, ErrorState, LoadingState, PageHeader, Section, StatusBadge } from '../../../shared/ui/index.ts'
import { listTypes, typesKey } from '../content/api.ts'
import { siteHref } from '../rules.ts'
import type { Site } from '../types.ts'
import {
  createWebhook,
  deleteWebhook,
  deliveriesKey,
  listDeliveries,
  listWebhooks,
  newWebhookSecret,
  privateAddressesAllowed,
  privateAddressesKey,
  sendAgain,
  sendTestEvent,
  updateWebhook,
  webhooksKey,
} from './api.ts'
import {
  addressProblem,
  DEFAULT_EVENTS,
  deliveryOutcome,
  durationText,
  eventLabel,
  EVENTS,
  headerProblem,
  keepsSavedValue,
  MAX_HEADERS,
  nameProblem,
  problemText,
  type HeaderRow,
} from './rules.ts'
import { SecretDialog } from './SecretDialog.tsx'
import type { Delivery, Webhook, WebhookEvent, WebhookInput } from './types.ts'
import { announceTest } from './announce.ts'
import './webhooks.css'

const CHANGED_MEANWHILE = 'Someone else changed this webhook in the meantime. It now shows their change; make yours again.'

// #/sites/<key>/settings/webhooks/new adds a webhook, …/webhooks/<id> shows and changes one.
export function WebhookPage({ site, id }: { site: Site; id: string | null }) {
  const hooks = useQuery({ queryKey: webhooksKey(site.id), queryFn: () => listWebhooks(site.id), enabled: id !== null })
  const hook = id === null ? null : (hooks.data?.find((h) => h.id === id) ?? null)
  usePageTitle(id === null ? 'Add webhook' : (hook?.name ?? null))
  const back = (
    <a className="inline-link page-back" href={siteHref(site.key, 'settings')}>
      <ArrowLeftIcon /> Settings of {site.name}
    </a>
  )
  if (id === null) {
    return (
      <>
        <PageHeader back={back} title="Add webhook" description="An address OwnCMS calls when entries of this site change." />
        <WebhookForm site={site} hook={null} />
      </>
    )
  }
  if (hooks.status === 'pending') return <LoadingState label="Loading the webhook…" />
  if (hooks.status === 'error') {
    return <ErrorState title="Couldn't load the webhook" message={errorMessage(hooks.error)} onRetry={() => hooks.refetch()} />
  }
  if (!hook) return <EmptyState title="There is no such webhook" description="It may have been deleted." action={back} />
  return <Existing site={site} hook={hook} back={back} />
}

function Existing({ site, hook, back }: { site: Site; hook: Webhook; back: ReactNode }) {
  const test = useMutation({ mutationFn: sendTestEvent })
  const rotate = useMutation({ mutationFn: newWebhookSecret, gcTime: 0, meta: { errorToast: true } })
  const remove = useMutation({ mutationFn: deleteWebhook, meta: { errorToast: true } })
  const [secret, setSecret] = useState<string | null>(null)

  async function sendTest() {
    try {
      announceTest(hook.name, await test.mutateAsync({ siteId: site.id, id: hook.id }))
    } catch (error) {
      toast.error(errorMessage(error))
    }
  }

  async function makeSecret() {
    const yes = await confirm({
      title: 'Make a new secret?',
      description: 'The old secret stops working at once: calls are signed with the new one. Give it to the receiving program right away.',
      confirmLabel: 'Make new secret',
      cancelLabel: 'Cancel',
    })
    if (!yes) return
    try {
      const result = await rotate.mutateAsync({ siteId: site.id, id: hook.id })
      setSecret(result.secret)
      rotate.reset()
    } catch {
      // The toast says what went wrong.
    }
  }

  async function destroy() {
    const yes = await confirm({
      title: `Delete ${hook.name}?`,
      description: "Its address is no longer called, and what was sent to it is forgotten. This can't be undone.",
      confirmLabel: 'Delete webhook',
      cancelLabel: 'Cancel',
    })
    if (!yes) return
    if (await wentThrough(remove.mutateAsync({ siteId: site.id, id: hook.id }))) {
      toast.success(`${hook.name} was deleted.`)
      navigateTo(siteHref(site.key, 'settings'))
    }
  }

  return (
    <>
      <PageHeader
        back={back}
        title={hook.name}
        description={hook.enabled ? hook.url : `${hook.url} · turned off`}
        actions={
          <Button disabled={test.isPending} onClick={() => void sendTest()}>
            {test.isPending ? 'Sending…' : 'Send test event'}
          </Button>
        }
      />
      <Deliveries site={site} hook={hook} />
      <WebhookForm key={`${hook.id}:${hook.version}`} site={site} hook={hook} />
      <Section
        title="Secret"
        description="Every call is signed with the webhook's secret, so the receiving program can check that it comes from OwnCMS."
      >
        <div className="inline-edit-row">
          <Button disabled={rotate.isPending} onClick={() => void makeSecret()}>
            Make a new secret
          </Button>
          <a href={guideHref('Webhooks', 'checking-that-a-call-comes-from-owncms')} target="_blank" rel="noreferrer noopener">
            How to check a call<span className="visually-hidden"> (opens in a new tab)</span>
          </a>
        </div>
      </Section>
      <Section title="Delete webhook" tone="danger" description="Its address is no longer called.">
        <div>
          <Button data-variant="destructive" disabled={remove.isPending} onClick={() => void destroy()}>
            Delete webhook
          </Button>
        </div>
      </Section>
      <SecretDialog name={hook.name} secret={secret} onClose={() => setSecret(null)} />
    </>
  )
}

function DeliveryRow({ site, hook, d }: { site: Site; hook: Webhook; d: Delivery }) {
  const again = useMutation({ mutationFn: sendAgain })
  const outcome = deliveryOutcome(d)
  async function send() {
    try {
      const next = await again.mutateAsync({ siteId: site.id, id: hook.id, delivery: d.id })
      if (next.state === 'delivered') toast.success(`Sent again: ${hook.name} answered ${next.status_code}.`)
      else toast.error(`Sent again, but not delivered. ${problemText(next)}`)
    } catch (error) {
      toast.error(errorMessage(error))
    }
  }
  return (
    <li className="record-row">
      <div className="record-main">
        <h3 className="record-title">
          {eventLabel(d.event)} <StatusBadge tone={outcome.tone}>{outcome.text}</StatusBadge>
        </h3>
        <ul className="record-facts">
          <li>
            <time dateTime={isoTimestamp(d.created_at)}>{formatDateTime(d.created_at)}</time>
          </li>
          {d.attempts > 0 ? <li>Took {durationText(d.duration_ms)}</li> : null}
          {d.attempts > 1 ? <li>Sent {d.attempts} times</li> : null}
          {d.error && d.state !== 'delivered' && !d.error.startsWith('sent again by hand') ? <li>{problemText(d)}</li> : null}
        </ul>
        {d.response ? (
          <details className="webhook-answer">
            <summary>Answer</summary>
            <pre>{d.response}</pre>
          </details>
        ) : null}
      </div>
      <div className="record-actions">
        <Button disabled={again.isPending} onClick={() => void send()}>
          {again.isPending ? 'Sending…' : 'Send again'}
          <span className="visually-hidden">
            {' '}
            ({eventLabel(d.event)}, {formatDateTime(d.created_at)})
          </span>
        </Button>
      </div>
    </li>
  )
}

function Deliveries({ site, hook }: { site: Site; hook: Webhook }) {
  // While something waits to be sent, look again now and then.
  const deliveries = useQuery({
    queryKey: deliveriesKey(site.id, hook.id),
    queryFn: () => listDeliveries(site.id, hook.id),
    refetchInterval: (query) => (query.state.data?.some((d) => d.state === 'pending') ? 5000 : 30000),
  })
  return (
    <Section title="Recent deliveries" description="The last 50 events sent to this address. Those that failed are tried again after 1 minute, 5 minutes, 30 minutes, 2 hours and 12 hours.">
      {deliveries.status === 'pending' ? <LoadingState label="Loading the deliveries…" /> : null}
      {deliveries.status === 'error' ? (
        <ErrorState title="Couldn't load the deliveries" message={errorMessage(deliveries.error)} onRetry={() => deliveries.refetch()} />
      ) : null}
      {deliveries.status === 'success' && deliveries.data.length === 0 ? (
        <p className="muted">Nothing sent yet. Send a test event to try the address.</p>
      ) : null}
      {deliveries.status === 'success' && deliveries.data.length > 0 ? (
        <ul className="record-list" aria-label="Recent deliveries">
          {deliveries.data.map((d) => (
            <DeliveryRow key={d.id} site={site} hook={hook} d={d} />
          ))}
        </ul>
      ) : null}
    </Section>
  )
}

type Errors = { name?: string; url?: string; events?: string; types?: string; headers?: Record<number, string> }

let nextHeaderKey = 1
const headerRow = (name = '', savedName: string | null = null): HeaderRow => ({ key: nextHeaderKey++, name, value: '', savedName })

// Whether the rows differ from what is saved: other names, or a new value.
function headersChanged(rows: HeaderRow[], saved: string[]): boolean {
  if (rows.length !== saved.length) return true
  return rows.some((r, i) => r.value.trim() !== '' || r.name.trim().toLowerCase() !== saved[i].toLowerCase())
}

function HeadersSection({
  rows,
  saved,
  errors,
  onChange,
}: {
  rows: HeaderRow[]
  saved: boolean
  errors: Record<number, string>
  onChange: (rows: HeaderRow[]) => void
}) {
  const update = (key: number, change: Partial<HeaderRow>) => onChange(rows.map((r) => (r.key === key ? { ...r, ...change } : r)))
  return (
    <Section
      title="Extra headers"
      description="For receivers that want a key with every call, such as a deploy hook that expects Authorization with Bearer and its token. Values are kept secret and not shown again."
    >
      <div className="form">
        {rows.length > 0 ? (
          <ul className="webhook-headers" aria-label="Extra headers">
            {rows.map((row, i) => {
              const keeps = saved && keepsSavedValue(row)
              const problem = errors[row.key]
              return (
                <li key={row.key} className="webhook-header-row">
                  <Field invalid={problem ? true : undefined}>
                    <FieldLabel>Name</FieldLabel>
                    <Input value={row.name} autoComplete="off" spellCheck={false} placeholder="Authorization" onValueChange={(v) => update(row.key, { name: v })} />
                    {problem ? <FieldError match>{problem}</FieldError> : null}
                  </Field>
                  <Field>
                    <FieldLabel>Value</FieldLabel>
                    <Input
                      type="password"
                      value={row.value}
                      autoComplete="new-password"
                      spellCheck={false}
                      placeholder={keeps ? 'Saved; enter a new one to replace it' : 'Bearer …'}
                      onValueChange={(v) => update(row.key, { value: v })}
                    />
                  </Field>
                  <Button onClick={() => onChange(rows.filter((r) => r.key !== row.key))}>
                    Remove<span className="visually-hidden"> header {row.name.trim() || i + 1}</span>
                  </Button>
                </li>
              )
            })}
          </ul>
        ) : (
          <p className="muted">None. Calls carry only the signature.</p>
        )}
        {rows.length < MAX_HEADERS ? (
          <div>
            <Button onClick={() => onChange([...rows, headerRow()])}>Add header</Button>
          </div>
        ) : null}
      </div>
    </Section>
  )
}

function WebhookForm({ site, hook }: { site: Site; hook: Webhook | null }) {
  const types = useQuery({ queryKey: typesKey(site.key), queryFn: () => listTypes(site.key) })
  const privateAllowed = useQuery({ queryKey: privateAddressesKey, queryFn: privateAddressesAllowed, staleTime: Infinity }).data === true
  const [draft, setDraft] = useState<WebhookInput>(
    hook
      ? { name: hook.name, url: hook.url, events: hook.events, types: hook.types, enabled: hook.enabled }
      : { name: '', url: '', events: DEFAULT_EVENTS, types: [], enabled: true },
  )
  const [someTypes, setSomeTypes] = useState(draft.types.length > 0)
  const [headers, setHeaders] = useState<HeaderRow[]>(() => (hook?.headers ?? []).map((name) => headerRow(name, name)))
  const [errors, setErrors] = useState<Errors>({})
  const [problem, setProblem] = useState<string | null>(null)
  const [secret, setSecret] = useState<{ id: string; name: string; secret: string } | null>(null)
  const create = useMutation({ mutationFn: createWebhook, gcTime: 0 })
  const change = useMutation({ mutationFn: updateWebhook })
  const busy = create.isPending || change.isPending

  function set<K extends keyof WebhookInput>(key: K, value: WebhookInput[K]) {
    setDraft((d) => ({ ...d, [key]: value }))
    setErrors((e) => ({ ...e, [key]: undefined }))
    setProblem(null)
  }

  function toggle<T extends string>(list: T[], value: T, on: boolean): T[] {
    return on ? [...list.filter((v) => v !== value), value] : list.filter((v) => v !== value)
  }

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const found: Errors = {
      name: nameProblem(draft.name) ?? undefined,
      url: addressProblem(draft.url) ?? undefined,
      events: draft.events.length === 0 ? 'Choose at least one.' : undefined,
      types: someTypes && draft.types.length === 0 ? 'Choose at least one content type, or all of them.' : undefined,
    }
    const headerErrors: Record<number, string> = {}
    for (const row of headers) {
      const p = headerProblem(row, headers)
      if (p) headerErrors[row.key] = p
    }
    if (Object.keys(headerErrors).length > 0) found.headers = headerErrors
    if (Object.values(found).some(Boolean)) {
      setErrors(found)
      return
    }
    const input: WebhookInput = { ...draft, name: draft.name.trim(), url: draft.url.trim(), types: someTypes ? draft.types : [] }
    // Headers go along only when they changed, so saving something else doesn't touch them.
    if (!hook || headersChanged(headers, hook.headers)) {
      input.headers = headers.map((r) => ({ name: r.name.trim(), value: r.value.trim() || undefined }))
    }
    try {
      if (hook) {
        await change.mutateAsync({ siteId: site.id, id: hook.id, version: hook.version, ...input })
        toast.success(`${input.name} was saved.`)
      } else {
        const made = await create.mutateAsync({ siteId: site.id, ...input })
        create.reset()
        setSecret({ id: made.id, name: made.name, secret: made.secret })
      }
    } catch (error) {
      setProblem(error instanceof ApiError && error.status === 409 && /meantime/i.test(error.message) ? CHANGED_MEANWHILE : errorMessage(error))
    }
  }

  return (
    <>
      <form className="form webhook-form" onSubmit={submit} noValidate>
        <Section title={hook ? 'Address and events' : 'The webhook'}>
          <div className="form">
            <Field invalid={errors.name ? true : undefined}>
              <FieldLabel>Name</FieldLabel>
              <Input value={draft.name} autoComplete="off" autoFocus={!hook} placeholder="Rebuild the website" onValueChange={(v) => set('name', v)} />
              <FieldDescription>What it is for; shown here and in the activity log.</FieldDescription>
              {errors.name ? <FieldError match>{errors.name}</FieldError> : null}
            </Field>
            <Field invalid={errors.url ? true : undefined}>
              <FieldLabel>Address</FieldLabel>
              <Input value={draft.url} autoComplete="off" spellCheck={false} inputMode="url" placeholder="https://example.com/rebuild"
                onValueChange={(v) => set('url', v)} />
              <FieldDescription>
                {privateAllowed
                  ? 'OwnCMS sends the event there. This server is set up for trying webhooks out: it also calls addresses on itself and in your own network, and ones starting with http://.'
                  : 'OwnCMS sends the event there. Only addresses on the internet are called, not ones in your own network.'}
              </FieldDescription>
              {errors.url ? <FieldError match>{errors.url}</FieldError> : null}
            </Field>
          </div>
        </Section>

        <Section title="When it is called">
          <div className="form">
            <fieldset className="webhook-choices">
              <legend className="inline-text-label">When an entry is</legend>
              {EVENTS.map((e) => (
                <Field key={e.event} className="check-field">
                  <Checkbox checked={draft.events.includes(e.event)} onCheckedChange={(next) => set('events', toggle<WebhookEvent>(draft.events, e.event, next === true))}>
                    <CheckboxIndicator />
                  </Checkbox>
                  <div className="choice-text">
                    <FieldLabel>{e.label}</FieldLabel>
                    <FieldDescription>{e.description}</FieldDescription>
                  </div>
                </Field>
              ))}
              {errors.events ? <p className="form-error" role="alert">{errors.events}</p> : null}
            </fieldset>
            <Field>
              <FieldLabel>Entries of</FieldLabel>
              <RadioGroup value={someTypes ? 'some' : 'all'} onValueChange={(v) => { setSomeTypes(v === 'some'); setErrors((e) => ({ ...e, types: undefined })) }}>
                <Field>
                  <Radio value="all">
                    <RadioIndicator />
                  </Radio>
                  <div className="choice-text">
                    <FieldLabel>Every content type</FieldLabel>
                  </div>
                </Field>
                <Field>
                  <Radio value="some">
                    <RadioIndicator />
                  </Radio>
                  <div className="choice-text">
                    <FieldLabel>Only some content types</FieldLabel>
                  </div>
                </Field>
              </RadioGroup>
            </Field>
            {someTypes ? (
              <fieldset className="webhook-choices">
                <legend className="visually-hidden">Content types</legend>
                {types.status === 'success' && types.data.length === 0 ? <p className="muted">This site has no content types yet.</p> : null}
                {types.data?.map((t) => (
                  <Field key={t.key} className="check-field">
                    <Checkbox checked={draft.types.includes(t.key)} onCheckedChange={(next) => set('types', toggle(draft.types, t.key, next === true))}>
                      <CheckboxIndicator />
                    </Checkbox>
                    <div className="choice-text">
                      <FieldLabel>{t.name}</FieldLabel>
                    </div>
                  </Field>
                ))}
                {errors.types ? <p className="form-error" role="alert">{errors.types}</p> : null}
              </fieldset>
            ) : null}
            <Field className="switch-field">
              <Switch checked={draft.enabled} onCheckedChange={(next) => set('enabled', next === true)}>
                <SwitchThumb />
              </Switch>
              <div className="choice-text">
                <FieldLabel>On</FieldLabel>
                <FieldDescription>
                  {draft.enabled ? 'Events are sent as they happen.' : 'Nothing is sent until you turn it on again; a test event still works.'}
                </FieldDescription>
              </div>
            </Field>
          </div>
        </Section>

        <HeadersSection
          rows={headers}
          saved={hook !== null}
          errors={errors.headers ?? {}}
          onChange={(rows) => {
            setHeaders(rows)
            setErrors((e) => ({ ...e, headers: undefined }))
            setProblem(null)
          }}
        />

        {problem ? (
          <p className="form-error" role="alert">
            {problem}
          </p>
        ) : null}
        <div className="form-actions">
          <a href={siteHref(site.key, 'settings')}>Cancel</a>
          <Button type="submit" data-variant="solid" disabled={busy}>
            {busy ? 'Saving…' : hook ? 'Save' : 'Add webhook'}
          </Button>
        </div>
      </form>
      <SecretDialog
        name={secret?.name ?? ''}
        secret={secret?.secret ?? null}
        onClose={() => {
          const id = secret?.id
          setSecret(null)
          if (id) navigateTo(siteHref(site.key, 'settings', 'webhooks', id))
        }}
      />
    </>
  )
}
