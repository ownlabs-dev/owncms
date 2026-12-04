import { confirm } from '@ui-sdk/react/alert-dialog'
import { Button } from '@ui-sdk/react/button'
import { Dialog, DialogBackdrop, DialogClose, DialogContent, DialogDescription, DialogTitle } from '@ui-sdk/react/dialog'
import { Field, FieldDescription, FieldError, FieldLabel } from '@ui-sdk/react/field'
import { Input } from '@ui-sdk/react/input'
import { Radio, RadioGroup, RadioIndicator } from '@ui-sdk/react/radio'
import { toast } from '@ui-sdk/react/toast'
import { useState, type FormEvent } from 'react'
import { errorMessage } from '../../shared/api/index.ts'
import { formatDateTime, isoTimestamp } from '../../shared/format/index.ts'
import { useMutation, useQuery, wentThrough } from '../../shared/query/index.ts'
import { copyText, ErrorState, FormDialog, LoadingState, Section } from '../../shared/ui/index.ts'
import { createKey, deleteKey, keysKey, listKeys } from './api.ts'
import { contentAddress, keyKindLabel, keyNameProblem, overviewAddress } from './rules.ts'
import type { KeyKind, Site, WebsiteKey } from './types.ts'

// Where websites and AI programs read what the site publishes.
export function ContentAddresses({ site }: { site: Site }) {
  const address = contentAddress(window.location.origin, site.key)
  const overview = overviewAddress(window.location.origin, site.key)
  return (
    <div className="content-addresses">
      <div className="content-address">
        <span className="inline-text-label">Address of the content</span>
        <code>{address}</code>
        <Button onClick={() => copyText(address)}>
          Copy<span className="visually-hidden"> address of the content</span>
        </Button>
        <p className="muted">
          Your website reads this site's content from this address. Every entry can also be read as plain text, the way
          AI programs read it best.
        </p>
      </div>
      <div className="content-address">
        <span className="inline-text-label">Overview for AI programs</span>
        <code>{overview}</code>
        <Button onClick={() => copyText(overview)}>
          Copy<span className="visually-hidden"> address of the overview for AI programs</span>
        </Button>
        <p className="muted">Lists everything published, so an AI program finds its way around the site.</p>
      </div>
    </div>
  )
}

function KeyForm({ onSubmit }: { onSubmit: (name: string, kind: KeyKind) => Promise<void> }) {
  const [name, setName] = useState('')
  const [kind, setKind] = useState<KeyKind>('read')
  const [error, setError] = useState<string | null>(null)
  const [formError, setFormError] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const problem = keyNameProblem(name)
    if (problem) {
      setError(problem)
      return
    }
    setBusy(true)
    try {
      await onSubmit(name.trim(), kind)
    } catch (failure) {
      setFormError(errorMessage(failure))
      setBusy(false)
    }
  }

  return (
    <form className="form" onSubmit={submit} noValidate>
      <Field name="name" invalid={error ? true : undefined}>
        <FieldLabel>Website</FieldLabel>
        <Input
          value={name}
          autoComplete="off"
          placeholder="Company website"
          autoFocus
          onValueChange={(value) => {
            setName(value)
            setError(null)
            setFormError(null)
          }}
        />
        <FieldDescription>Helps you remember which website uses it.</FieldDescription>
        {error ? <FieldError match>{error}</FieldError> : null}
      </Field>
      <Field>
        <FieldLabel>What it may read</FieldLabel>
        <RadioGroup value={kind} onValueChange={(value) => value && setKind(value as KeyKind)}>
          <Field>
            <Radio value="read">
              <RadioIndicator />
            </Radio>
            <div className="choice-text">
              <FieldLabel>What is published</FieldLabel>
              <FieldDescription>For a website showing this site's content when not anyone may read it.</FieldDescription>
            </div>
          </Field>
          <Field>
            <Radio value="preview">
              <RadioIndicator />
            </Radio>
            <div className="choice-text">
              <FieldLabel>Drafts too</FieldLabel>
              <FieldDescription>
                For a preview of your website: it shows entries as they will look before they are published. Keep it
                away from visitors.
              </FieldDescription>
            </div>
          </Field>
        </RadioGroup>
      </Field>
      {formError ? (
        <p className="form-error" role="alert">
          {formError}
        </p>
      ) : null}
      <div className="form-actions">
        <DialogClose disabled={busy}>Cancel</DialogClose>
        <Button type="submit" data-variant="solid" disabled={busy}>
          {busy ? 'Making…' : 'Make key'}
        </Button>
      </div>
    </form>
  )
}

// The new key, shown once.
function NewKeyDialog({ name, secret, onClose }: { name: string; secret: string | null; onClose: () => void }) {
  return (
    <Dialog
      open={secret !== null}
      onOpenChange={(next, details) => {
        if (next) return
        if (details.reason === 'outside-press') {
          details.cancel()
          return
        }
        onClose()
      }}
    >
      <DialogBackdrop />
      <DialogContent>
        <div className="dialog-head">
          <DialogTitle>Your new key</DialogTitle>
          <DialogDescription>
            Copy the key for "{name}" now and give it to your website. It will not be shown again. If you lose it, revoke
            the key and make a new one.
          </DialogDescription>
        </div>
        <div className="form">
          <Field name="secret">
            <FieldLabel>Key</FieldLabel>
            <Input readOnly value={secret ?? ''} spellCheck={false} autoComplete="off" onFocus={(event) => event.currentTarget.select()} />
          </Field>
          <div className="form-actions">
            <Button onClick={() => secret && copyText(secret)}>Copy key</Button>
            <DialogClose data-variant="solid">I've saved it</DialogClose>
          </div>
        </div>
      </DialogContent>
    </Dialog>
  )
}

function KeyRow({ entry, onRevoke }: { entry: WebsiteKey; onRevoke: (entry: WebsiteKey) => Promise<void> }) {
  return (
    <li className="record-row">
      <div className="record-main">
        <h3 className="record-title">{entry.name}</h3>
        <ul className="record-facts">
          <li>{keyKindLabel(entry.kind)}</li>
          <li>
            Made <time dateTime={isoTimestamp(entry.created_at)}>{formatDateTime(entry.created_at)}</time> by {entry.created_by}
          </li>
          <li>{entry.last_used_at ? `Last used ${formatDateTime(entry.last_used_at)}` : 'Never used'}</li>
        </ul>
      </div>
      <div className="record-actions">
        <Button data-variant="destructive" pendingAnnouncement="Revoking" onClick={() => onRevoke(entry)}>
          Revoke<span className="visually-hidden"> key {entry.name}</span>
        </Button>
      </div>
    </li>
  )
}

export function WebsiteKeys({ site }: { site: Site }) {
  const keys = useQuery({ queryKey: keysKey(site.id), queryFn: () => listKeys(site.id) })
  const [making, setMaking] = useState(false)
  const [secret, setSecret] = useState<string | null>(null)
  const [secretName, setSecretName] = useState('')
  // The new key is shown once from state, never kept with the mutation.
  const make = useMutation({ mutationFn: createKey, gcTime: 0 })
  const revoke = useMutation({ mutationFn: deleteKey, meta: { errorToast: true } })

  async function create(name: string, kind: KeyKind) {
    const result = await make.mutateAsync({ siteId: site.id, name, kind })
    setMaking(false)
    setSecretName(result.name)
    setSecret(result.key)
    make.reset()
  }

  async function remove(entry: WebsiteKey) {
    const yes = await confirm({
      title: `Revoke ${entry.name}?`,
      description: "The website that uses this key can no longer read with it, right away. This can't be undone.",
      confirmLabel: 'Revoke key',
      cancelLabel: 'Cancel',
    })
    if (!yes) return
    if (await wentThrough(revoke.mutateAsync({ siteId: site.id, id: entry.id }))) toast.success(`${entry.name} was revoked.`)
  }

  return (
    <Section
      title="Keys for websites"
      description={
        site.public
          ? 'Anyone may read what is published, so your website needs no key for that. A key that also reads drafts lets your website show entries before they are published.'
          : 'Not anyone may read this site: your website needs a key that reads what is published. A key that also reads drafts lets it show entries before they are published.'
      }
      actions={
        <Button data-variant="solid" onClick={() => setMaking(true)}>
          Make a key
        </Button>
      }
    >
      {keys.status === 'pending' ? <LoadingState label="Loading the keys…" /> : null}
      {keys.status === 'error' ? (
        <ErrorState title="Couldn't load the keys" message={errorMessage(keys.error)} onRetry={() => keys.refetch()} />
      ) : null}
      {keys.status === 'success' && keys.data.length === 0 ? <p className="muted">No keys yet.</p> : null}
      {keys.status === 'success' && keys.data.length > 0 ? (
        <ul className="record-list" aria-label="Keys for websites">
          {keys.data.map((entry) => (
            <KeyRow key={entry.id} entry={entry} onRevoke={remove} />
          ))}
        </ul>
      ) : null}
      <FormDialog
        open={making}
        onOpenChange={setMaking}
        title="Make a key"
        description="Make a key for a website that reads this site's content. You'll see it once, right after you make it."
      >
        <KeyForm onSubmit={create} />
      </FormDialog>
      <NewKeyDialog name={secretName} secret={secret} onClose={() => setSecret(null)} />
    </Section>
  )
}
