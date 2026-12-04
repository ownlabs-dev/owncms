import { Button } from '@ui-sdk/react/button'
import { Checkbox, CheckboxIndicator } from '@ui-sdk/react/checkbox'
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
import { addStorage, changeStorage, listStorages, storagesKey } from './api.ts'
import {
  draftOf,
  emptyDraft,
  KIND_LABEL,
  newStorageOf,
  SECRET_LABEL,
  secretsOf,
  settingsOf,
  validateDraft,
  type DraftErrors,
  type StorageDraft,
} from './rules.ts'
import type { Storage } from './types.ts'

// Adding a place (id null) or changing one: its own page, since the fields depend on the kind.
export function StorageForm({ id }: { id: string | null }) {
  const storages = useQuery({ queryKey: storagesKey, queryFn: listStorages, enabled: id !== null })
  const storage = id === null ? null : (storages.data?.find((s) => s.id === id) ?? null)
  usePageTitle(id === null ? ADD.storage : (storage?.name ?? null))
  const back = (
    <a className="inline-link page-back" href={hrefFor('storage')}>
      <ArrowLeftIcon /> {AREA.storage}
    </a>
  )
  if (id !== null) {
    if (storages.status === 'pending') return <LoadingState label="Loading the place…" />
    if (storages.status === 'error') {
      return <ErrorState title="Couldn't load the place" message={errorMessage(storages.error)} onRetry={() => storages.refetch()} />
    }
    if (!storage) return <EmptyState title="There is no such place" description="It may have been removed." action={back} />
  }
  return (
    <>
      <PageHeader
        back={back}
        title={storage ? storage.name : ADD.storage}
        description={
          storage
            ? KIND_LABEL[storage.settings.kind]
            : 'Another place to keep images and files, such as object storage or a server you reach over SFTP.'
        }
      />
      <Form key={storage?.id ?? 'new'} storage={storage} />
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
}: {
  label: string
  value: string
  onChange: (value: string) => void
  error?: string
  description?: ReactNode
  placeholder?: string
  autoFocus?: boolean
}) {
  return (
    <Field invalid={error ? true : undefined}>
      <FieldLabel>{label}</FieldLabel>
      <Input value={value} spellCheck={false} autoComplete="off" placeholder={placeholder} autoFocus={autoFocus} onValueChange={onChange} />
      {description ? <FieldDescription>{description}</FieldDescription> : null}
      {error ? <FieldError match>{error}</FieldError> : null}
    </Field>
  )
}

function Form({ storage }: { storage: Storage | null }) {
  const isNew = storage === null
  const saved = storage?.secrets_set ?? []
  const [draft, setDraft] = useState<StorageDraft>(storage ? draftOf(storage) : emptyDraft)
  const [errors, setErrors] = useState<DraftErrors>({})
  const [problem, setProblem] = useState<string | null>(null)
  // Keys pass through these: not kept after the change (gcTime 0).
  const add = useMutation({ mutationFn: addStorage, gcTime: 0 })
  const change = useMutation({ mutationFn: changeStorage, gcTime: 0 })
  const busy = add.isPending || change.isPending

  function set<K extends keyof StorageDraft>(key: K, value: StorageDraft[K]) {
    setDraft((d) => ({ ...d, [key]: value }))
    setErrors((e) => ({ ...e, [key]: undefined }))
    setProblem(null)
  }

  const keepHint = (name: keyof typeof SECRET_LABEL) =>
    saved.includes(name) ? `A ${SECRET_LABEL[name]} is saved; leave this empty to keep it.` : undefined

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const found = validateDraft(draft, saved)
    if (Object.values(found).some(Boolean)) {
      setErrors(found)
      return
    }
    setProblem(null)
    try {
      if (storage) {
        await change.mutateAsync({ id: storage.id, version: storage.version, name: draft.name.trim(), settings: settingsOf(draft), secrets: secretsOf(draft) })
        toast.success(`${draft.name.trim()} was changed.`)
      } else {
        const created = await add.mutateAsync(newStorageOf(draft))
        toast.success(created.current ? `${created.name} was added. New images and files go there now.` : `${created.name} was added.`)
      }
      navigateTo(hrefFor('storage'))
    } catch (error) {
      setProblem(errorMessage(error))
    }
  }

  return (
    <form className="form storage-form" onSubmit={submit} noValidate>
      <Section title="The place">
        <div className="form">
          <Text label="Name" value={draft.name} autoFocus={isNew} error={errors.name} onChange={(v) => set('name', v)}
            description="How the place is called here and in the activity log, such as Object storage in Falkenstein." />
          {isNew ? (
            <Field>
              <FieldLabel>Kind</FieldLabel>
              <RadioGroup value={draft.kind} onValueChange={(v) => v && set('kind', v as StorageDraft['kind'])}>
                <Field>
                  <Radio value="s3">
                    <RadioIndicator />
                  </Radio>
                  <div className="choice-text">
                    <FieldLabel>{KIND_LABEL.s3}</FieldLabel>
                    <FieldDescription>A bucket at Amazon, Hetzner, Backblaze, Cloudflare, MinIO or another provider.</FieldDescription>
                  </div>
                </Field>
                <Field>
                  <Radio value="sftp">
                    <RadioIndicator />
                  </Radio>
                  <div className="choice-text">
                    <FieldLabel>{KIND_LABEL.sftp}</FieldLabel>
                    <FieldDescription>A folder on a server or storage box you sign in to with a password or a key.</FieldDescription>
                  </div>
                </Field>
              </RadioGroup>
            </Field>
          ) : null}
        </div>
      </Section>

      {draft.kind === 's3' ? (
        <Section title="Bucket" description="As your provider shows them for the bucket and its access key.">
          <div className="form">
            <Text label="Endpoint" value={draft.endpoint} error={errors.endpoint} placeholder="https://fsn1.your-objectstorage.com"
              onChange={(v) => set('endpoint', v)} description="The address of the service. Leave it empty for Amazon." />
            <Text label="Region" value={draft.region} error={errors.region} placeholder="eu-central-1" onChange={(v) => set('region', v)} />
            <Text label="Bucket" value={draft.bucket} error={errors.bucket} onChange={(v) => set('bucket', v)} />
            <Text label="Folder in the bucket" value={draft.prefix} onChange={(v) => set('prefix', v)}
              description="Optional. Keeps OwnCMS's files apart when others share the bucket." />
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
      ) : (
        <Section title="Server" description="The server and the account OwnCMS signs in with.">
          <div className="form">
            <Text label="Server" value={draft.addr} error={errors.addr} placeholder="storage.example.com:23" onChange={(v) => set('addr', v)}
              description="The server's name, with :port if it isn't 22." />
            <Text label="User name" value={draft.user} error={errors.user} onChange={(v) => set('user', v)} />
            <PasswordField name="password" label="Password" autoComplete="new-password" value={draft.password} error={errors.password}
              description={keepHint('password') ?? 'Or sign in with a private key below.'} onValueChange={(v) => set('password', v)} />
            <Field>
              <FieldLabel>Private key</FieldLabel>
              <Textarea className="storage-key" autoResize spellCheck={false} autoComplete="off" value={draft.privateKey}
                placeholder="-----BEGIN OPENSSH PRIVATE KEY-----" onValueChange={(v) => set('privateKey', v)} />
              <FieldDescription>{keepHint('private_key') ?? 'Optional, instead of or besides the password.'}</FieldDescription>
            </Field>
            <PasswordField name="passphrase" label="Passphrase of the private key" autoComplete="new-password" value={draft.passphrase}
              description="Only if the key is protected with one." onValueChange={(v) => set('passphrase', v)} />
            <Field invalid={errors.hostKeys ? true : undefined}>
              <FieldLabel>The server's public key</FieldLabel>
              <Textarea className="storage-key" autoResize spellCheck={false} autoComplete="off" value={draft.hostKeys}
                placeholder="storage.example.com ssh-ed25519 AAAA…" onValueChange={(v) => set('hostKeys', v)} />
              <FieldDescription>
                One per line, as ssh-keyscan prints them. OwnCMS only talks to the server that has this key.
              </FieldDescription>
              {errors.hostKeys ? <FieldError match>{errors.hostKeys}</FieldError> : null}
            </Field>
            <Text label="Folder" value={draft.root} placeholder="owncms" onChange={(v) => set('root', v)}
              description="The folder on the server for the files; it must exist. Empty is the home folder." />
          </div>
        </Section>
      )}

      {isNew ? (
        <Field className="check-field">
          <Checkbox checked={draft.use} onCheckedChange={(next) => set('use', next === true)}>
            <CheckboxIndicator />
          </Checkbox>
          <div className="choice-text">
            <FieldLabel>Use for new images and files</FieldLabel>
            <FieldDescription>Those already uploaded stay where they are.</FieldDescription>
          </div>
        </Field>
      ) : (
        <p className="muted">
          Secret fields left empty keep what is saved
          {saved.length ? ` (saved: ${saved.map((name) => SECRET_LABEL[name]).join(', ')})` : ''}. Images and files already kept here
          must still be there after a change.
        </p>
      )}

      {problem ? (
        <p className="form-error" role="alert">
          {problem}
        </p>
      ) : null}
      <div className="form-actions">
        <a href={hrefFor('storage')}>Cancel</a>
        <Button type="submit" data-variant="solid" disabled={busy}>
          {busy ? 'Checking the place…' : isNew ? ADD.storage : 'Save'}
        </Button>
      </div>
    </form>
  )
}
