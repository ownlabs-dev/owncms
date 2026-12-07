import { Button } from '@ui-sdk/react/button'
import { Field, FieldDescription, FieldError, FieldLabel } from '@ui-sdk/react/field'
import { Input } from '@ui-sdk/react/input'
import { Radio, RadioGroup, RadioIndicator } from '@ui-sdk/react/radio'
import { Switch, SwitchThumb } from '@ui-sdk/react/switch'
import { Textarea } from '@ui-sdk/react/textarea'
import { toast } from '@ui-sdk/react/toast'
import { useState, type FormEvent, type ReactNode } from 'react'
import { errorMessage } from '../../shared/api/index.ts'
import { ADD, AREA } from '../../shared/areas/index.ts'
import { usePageTitle } from '../../shared/hooks/index.ts'
import { useMutation, useQuery } from '../../shared/query/index.ts'
import { hrefFor, navigateTo } from '../../shared/routing/index.ts'
import { ArrowLeftIcon, EmptyState, ErrorState, LoadingState, PageHeader, PasswordField, Section } from '../../shared/ui/index.ts'
import { addPlace, backupsKey, backupStatus, changePlace, testSettings } from './api.ts'
import { RecoveryKeyDialog } from './RecoveryKeyDialog.tsx'
import {
  draftOf,
  emptyDraft,
  KIND_LABEL,
  newPlaceOf,
  SECRET_LABEL,
  secretsOf,
  settingsOf,
  validateConnection,
  validateSchedule,
  type DraftErrors,
  type PlaceDraft,
} from './rules.ts'
import type { Place, PlaceKind, TestResult } from './types.ts'

// Adding a place (id null), or changing how one is reached: its own page, since the fields depend on the kind.
export function PlaceForm({ id }: { id: string | null }) {
  const status = useQuery({ queryKey: backupsKey, queryFn: backupStatus, enabled: id !== null })
  const place = id === null ? null : (status.data?.targets.find((t) => t.id === id) ?? null)
  usePageTitle(id === null ? ADD.backup : place ? `${place.name}: connection` : null)
  const back = (
    <a className="inline-link page-back" href={place ? hrefFor('backups', place.id) : hrefFor('backups')}>
      <ArrowLeftIcon /> {place ? place.name : AREA.backups}
    </a>
  )
  if (id !== null) {
    if (status.status === 'pending') return <LoadingState label="Loading the place…" />
    if (status.status === 'error') {
      return <ErrorState title="Couldn't load the place" message={errorMessage(status.error)} onRetry={() => status.refetch()} />
    }
    if (!place) return <EmptyState title="There is no such place for backups" description="It may have been removed." action={back} />
  }
  return (
    <>
      <PageHeader
        back={back}
        title={place ? `Connection of ${place.name}` : ADD.backup}
        description={
          place
            ? 'Change the address or the keys, for example when a password changed. The settings must still lead to the backups already there.'
            : 'Where the backups of this instance go. Choose a place away from this server, so a backup survives when the server is lost.'
        }
      />
      <Form key={place?.id ?? 'new'} place={place} />
    </>
  )
}

function Text({
  label,
  value,
  onChange,
  error,
  description,
  placeholder,
  autoFocus,
  inputMode,
}: {
  label: string
  value: string
  onChange: (value: string) => void
  error?: string
  description?: ReactNode
  placeholder?: string
  autoFocus?: boolean
  inputMode?: 'numeric'
}) {
  return (
    <Field invalid={error ? true : undefined}>
      <FieldLabel>{label}</FieldLabel>
      <Input
        value={value}
        spellCheck={false}
        autoComplete="off"
        placeholder={placeholder}
        autoFocus={autoFocus}
        inputMode={inputMode}
        onValueChange={onChange}
      />
      {description ? <FieldDescription>{description}</FieldDescription> : null}
      {error ? <FieldError match>{error}</FieldError> : null}
    </Field>
  )
}

const KIND_HINT: Record<PlaceKind, string> = {
  s3: 'A bucket at Amazon, Hetzner, Backblaze, Cloudflare, MinIO or another provider.',
  sftp: 'A folder on a server or storage box you sign in to with a password or a key.',
  local: 'A folder on this server, best on another disk or a mounted network share. It must exist already.',
}

// The fields of the connection, by kind.
export function ConnectionFields({
  draft,
  errors,
  saved,
  set,
}: {
  draft: PlaceDraft
  errors: DraftErrors
  saved: Place['secrets_set']
  set: <K extends keyof PlaceDraft>(key: K, value: PlaceDraft[K]) => void
}) {
  const keepHint = (name: keyof typeof SECRET_LABEL) =>
    saved.includes(name) ? `A ${SECRET_LABEL[name]} is saved; leave this empty to keep it.` : undefined
  if (draft.kind === 'local') {
    return (
      <Section title="On this server">
        <div className="form">
          <Text label="Folder" value={draft.dir} error={errors.dir} placeholder="/mnt/backup/owncms" onChange={(v) => set('dir', v)}
            description="The full path on this server. It must not be inside the data directory." />
        </div>
      </Section>
    )
  }
  if (draft.kind === 's3') {
    return (
      <Section title="Bucket" description="As your provider shows them for the bucket and its access key.">
        <div className="form">
          <Text label="Endpoint" value={draft.endpoint} error={errors.endpoint} placeholder="https://fsn1.your-objectstorage.com"
            onChange={(v) => set('endpoint', v)} description="The address of the service. Leave it empty for Amazon." />
          <Text label="Region" value={draft.region} error={errors.region} placeholder="eu-central-1" onChange={(v) => set('region', v)} />
          <Text label="Bucket" value={draft.bucket} error={errors.bucket} onChange={(v) => set('bucket', v)} />
          <Text label="Folder in the bucket" value={draft.prefix} onChange={(v) => set('prefix', v)}
            description="Optional. Use a folder of its own for the backups, apart from images and files." />
          <Field className="switch-field">
            <Switch checked={draft.pathStyle} onCheckedChange={(next) => set('pathStyle', next === true)}>
              <SwitchThumb />
            </Switch>
            <div className="choice-text">
              <FieldLabel>Bucket in the path of the address</FieldLabel>
              <FieldDescription>Turn on if your provider asks for it, as MinIO does.</FieldDescription>
            </div>
          </Field>
          <Text label="Access key" value={draft.accessKeyId} error={errors.accessKeyId} onChange={(v) => set('accessKeyId', v)} />
          <PasswordField name="secret_access_key" label="Secret key" autoComplete="new-password" value={draft.secretAccessKey}
            error={errors.secretAccessKey} description={keepHint('secret_access_key')} onValueChange={(v) => set('secretAccessKey', v)} />
        </div>
      </Section>
    )
  }
  return (
    <Section title="Server" description="The server and the account OwnCMS signs in with.">
      <div className="form">
        <Text label="Server" value={draft.addr} error={errors.addr} placeholder="storage.example.com:23" onChange={(v) => set('addr', v)}
          description="The server's name, with :port if it isn't 22." />
        <Text label="User name" value={draft.user} error={errors.user} onChange={(v) => set('user', v)} />
        <PasswordField name="password" label="Password" autoComplete="new-password" value={draft.password} error={errors.password}
          description={keepHint('password') ?? 'Or sign in with a private key below.'} onValueChange={(v) => set('password', v)} />
        <Field>
          <FieldLabel>Private key</FieldLabel>
          <Textarea className="backup-key" autoResize spellCheck={false} autoComplete="off" value={draft.privateKey}
            placeholder="-----BEGIN OPENSSH PRIVATE KEY-----" onValueChange={(v) => set('privateKey', v)} />
          <FieldDescription>{keepHint('private_key') ?? 'Optional, instead of or besides the password.'}</FieldDescription>
        </Field>
        <PasswordField name="passphrase" label="Passphrase of the private key" autoComplete="new-password" value={draft.passphrase}
          description="Only if the key is protected with one." onValueChange={(v) => set('passphrase', v)} />
        <Field invalid={errors.hostKeys ? true : undefined}>
          <FieldLabel>The server's public key</FieldLabel>
          <Textarea className="backup-key" autoResize spellCheck={false} autoComplete="off" value={draft.hostKeys}
            placeholder="storage.example.com ssh-ed25519 AAAA…" onValueChange={(v) => set('hostKeys', v)} />
          <FieldDescription>One per line, as ssh-keyscan prints them. OwnCMS only talks to the server that has this key.</FieldDescription>
          {errors.hostKeys ? <FieldError match>{errors.hostKeys}</FieldError> : null}
        </Field>
        <Text label="Folder" value={draft.root} placeholder="owncms-backups" onChange={(v) => set('root', v)}
          description="The folder on the server for the backups; it must exist. Empty is the home folder." />
      </div>
    </Section>
  )
}

// When backups run and which are kept.
export function ScheduleFields({
  draft,
  errors,
  set,
}: {
  draft: PlaceDraft
  errors: DraftErrors
  set: <K extends keyof PlaceDraft>(key: K, value: PlaceDraft[K]) => void
}) {
  return (
    <div className="form">
      <Text label="Daily at" value={draft.times} error={errors.times} placeholder="03:00" onChange={(v) => set('times', v)}
        description="Times of day on the server's clock, separated by commas. Leave it empty to back up only when you start one." />
      <fieldset className="backups-keep">
        <legend>Which backups are kept</legend>
        <p className="muted">After each backup, older ones are removed except these.</p>
        <div className="backups-keep-fields">
          <Text label="Newest" inputMode="numeric" value={draft.keepLast} error={errors.keepLast} onChange={(v) => set('keepLast', v)} />
          <Text label="Days" inputMode="numeric" value={draft.keepDaily} error={errors.keepDaily} onChange={(v) => set('keepDaily', v)}
            description="One a day" />
          <Text label="Weeks" inputMode="numeric" value={draft.keepWeekly} error={errors.keepWeekly} onChange={(v) => set('keepWeekly', v)}
            description="One a week" />
          <Text label="Months" inputMode="numeric" value={draft.keepMonthly} error={errors.keepMonthly} onChange={(v) => set('keepMonthly', v)}
            description="One a month" />
        </div>
      </fieldset>
    </div>
  )
}

function testText(res: TestResult): { ok: boolean; text: string } {
  if (!res.ok) return { ok: false, text: res.error ? `${res.error[0].toUpperCase()}${res.error.slice(1)}.` : 'The place does not work.' }
  if (res.state === 'ours') return { ok: true, text: 'The connection works. Backups of this instance are there already and will be kept.' }
  if (res.state === 'other') {
    return { ok: false, text: 'The connection works, but the place holds backups locked with another recovery key. Choose another folder.' }
  }
  return { ok: true, text: 'The connection works: OwnCMS could write, read and delete a small file there.' }
}

function Form({ place }: { place: Place | null }) {
  const isNew = place === null
  const saved = place?.secrets_set ?? []
  const [draft, setDraft] = useState<PlaceDraft>(place ? draftOf(place) : emptyDraft)
  const [errors, setErrors] = useState<DraftErrors>({})
  const [problem, setProblem] = useState<string | null>(null)
  const [tested, setTested] = useState<{ ok: boolean; text: string } | null>(null)
  const [shownKey, setShownKey] = useState<{ key: string; placeId: string } | null>(null)
  // Keys pass through these: not kept after the change (gcTime 0).
  const add = useMutation({ mutationFn: addPlace, gcTime: 0 })
  const change = useMutation({ mutationFn: changePlace, gcTime: 0 })
  const test = useMutation({ mutationFn: testSettings, gcTime: 0, meta: { changesNoData: true } })
  const busy = add.isPending || change.isPending

  function set<K extends keyof PlaceDraft>(key: K, value: PlaceDraft[K]) {
    setDraft((d) => ({ ...d, [key]: value }))
    setErrors((e) => ({ ...e, [key]: undefined }))
    setProblem(null)
    setTested(null)
  }

  function check(): boolean {
    const found = { ...validateConnection(draft, saved), ...(isNew ? validateSchedule(draft) : {}) }
    if (Object.values(found).some(Boolean)) {
      setErrors(found)
      return false
    }
    return true
  }

  async function testIt() {
    const found = validateConnection(draft, saved)
    if (Object.values(found).some(Boolean)) {
      setErrors(found)
      return
    }
    try {
      setTested(testText(await test.mutateAsync({ settings: settingsOf(draft), secrets: secretsOf(draft) })))
    } catch (error) {
      setTested({ ok: false, text: errorMessage(error) })
    }
  }

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (!check()) return
    setProblem(null)
    try {
      if (place) {
        await change.mutateAsync({ id: place.id, name: draft.name.trim(), settings: settingsOf(draft), secrets: secretsOf(draft) })
        toast.success(`${draft.name.trim()} was changed.`)
        navigateTo(hrefFor('backups', place.id))
      } else {
        const added = await add.mutateAsync(newPlaceOf(draft))
        toast.success(`${added.target.name} was added.`)
        if (added.recovery_key) setShownKey({ key: added.recovery_key, placeId: added.target.id })
        else navigateTo(hrefFor('backups', added.target.id))
      }
    } catch (error) {
      setProblem(errorMessage(error))
    }
  }

  return (
    <>
    <form className="form backups-form" onSubmit={submit} noValidate>
      <Section title="The place">
        <div className="form">
          <Text label="Name" value={draft.name} autoFocus={isNew} error={errors.name} onChange={(v) => set('name', v)}
            description="How the place is called here and in the activity log, such as Storage box in Helsinki." />
          {isNew ? (
            <Field>
              <FieldLabel>Kind</FieldLabel>
              <RadioGroup value={draft.kind} onValueChange={(v) => v && set('kind', v as PlaceKind)}>
                {(['s3', 'sftp', 'local'] as const).map((kind) => (
                  <Field key={kind}>
                    <Radio value={kind}>
                      <RadioIndicator />
                    </Radio>
                    <div className="choice-text">
                      <FieldLabel>{KIND_LABEL[kind]}</FieldLabel>
                      <FieldDescription>{KIND_HINT[kind]}</FieldDescription>
                    </div>
                  </Field>
                ))}
              </RadioGroup>
            </Field>
          ) : (
            <p className="muted">{KIND_LABEL[draft.kind]}</p>
          )}
        </div>
      </Section>

      <ConnectionFields draft={draft} errors={errors} saved={saved} set={set} />

      {isNew ? (
        <>
          <div className="backups-test">
            <Button disabled={test.isPending} onClick={() => void testIt()}>
              {test.isPending ? 'Testing…' : 'Test connection'}
            </Button>
            {tested ? (
              <p className={tested.ok ? 'backups-test-ok' : 'form-error'} role="status">
                {tested.text}
              </p>
            ) : null}
          </div>
          <Section title="Schedule and keeping">
            <ScheduleFields draft={draft} errors={errors} set={set} />
          </Section>
        </>
      ) : (
        <p className="muted">
          Secret fields left empty keep what is saved
          {saved.length ? ` (saved: ${saved.map((name) => SECRET_LABEL[name]).join(', ')})` : ''}. When the server, the user
          name, the bucket or the access key changes, enter the password or key again.
        </p>
      )}

      {problem ? (
        <p className="form-error" role="alert">
          {problem}
        </p>
      ) : null}
      <div className="form-actions">
        <a href={place ? hrefFor('backups', place.id) : hrefFor('backups')}>Cancel</a>
        <Button type="submit" data-variant="solid" disabled={busy}>
          {busy ? 'Checking the place…' : isNew ? ADD.backup : 'Save'}
        </Button>
      </div>
    </form>
      <RecoveryKeyDialog
        recoveryKey={shownKey?.key ?? null}
        onClose={() => {
          const id = shownKey?.placeId
          setShownKey(null)
          if (id) navigateTo(hrefFor('backups', id))
        }}
      />
    </>
  )
}
