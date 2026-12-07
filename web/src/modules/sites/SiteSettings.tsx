import { Button } from '@ui-sdk/react/button'
import { DialogClose } from '@ui-sdk/react/dialog'
import { Field, FieldDescription, FieldError, FieldLabel } from '@ui-sdk/react/field'
import { Input } from '@ui-sdk/react/input'
import { Radio, RadioGroup, RadioIndicator } from '@ui-sdk/react/radio'
import { Switch, SwitchThumb } from '@ui-sdk/react/switch'
import { toast } from '@ui-sdk/react/toast'
import { useState, type FormEvent, type ReactNode } from 'react'
import { ApiError, errorMessage } from '../../shared/api/index.ts'
import { usePageTitle } from '../../shared/hooks/index.ts'
import { useMutation, wentThrough } from '../../shared/query/index.ts'
import { hrefFor, navigateTo, replaceHash } from '../../shared/routing/index.ts'
import { useSession } from '../../shared/session/index.ts'
import { EmptyState, ErrorState, FormDialog, InlineText, LoadingState, PageHeader, Section } from '../../shared/ui/index.ts'
import { deleteSite, updateSite } from './api.ts'
import { NumberField } from './content/controls.tsx'
import { LanguagesEditor } from './LanguagesEditor.tsx'
import { keyProblem, languageName, nameProblem, siteHref } from './rules.ts'
import { SiteNotFound } from './SiteOverview.tsx'
import type { Site, SiteChange } from './types.ts'
import { useSite } from './useSite.ts'
import { WebhookPage } from './webhooks/WebhookPage.tsx'
import { WebhooksSection } from './webhooks/WebhooksSection.tsx'
import { ContentAddresses, WebsiteKeys } from './WebsiteKeys.tsx'

// Someone else changed the site since it was loaded: the page shows their change (every change reloads
// what is on screen), and the person repeats theirs on it.
const CHANGED_MEANWHILE = 'Someone else changed this site in the meantime. Its settings are now as they left them; make your change again.'

function changeError(error: unknown): string {
  return error instanceof ApiError && error.status === 409 && /meantime/i.test(error.message)
    ? CHANGED_MEANWHILE
    : errorMessage(error)
}

function DeleteSiteForm({ site, onDelete }: { site: Site; onDelete: (confirm: string) => Promise<void> }) {
  const [confirm, setConfirm] = useState('')
  const [error, setError] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (confirm.trim() !== site.name && confirm.trim() !== site.key) {
      setError(`Type ${site.name} to confirm.`)
      return
    }
    setBusy(true)
    try {
      await onDelete(confirm.trim())
    } catch (failure) {
      setError(errorMessage(failure))
      setBusy(false)
    }
  }

  return (
    <form className="form" onSubmit={submit} noValidate>
      <Field name="confirm" invalid={error ? true : undefined}>
        <FieldLabel>Type {site.name} to confirm</FieldLabel>
        <Input
          value={confirm}
          autoComplete="off"
          spellCheck={false}
          autoFocus
          onValueChange={(value) => {
            setConfirm(value)
            setError(null)
          }}
        />
        {error ? <FieldError match>{error}</FieldError> : null}
      </Field>
      <div className="form-actions">
        <DialogClose disabled={busy}>Cancel</DialogClose>
        <Button type="submit" data-variant="destructive" disabled={busy}>
          {busy ? 'Deleting…' : 'Delete site'}
        </Button>
      </div>
    </form>
  )
}

function LanguagesSetting({ site, onSave }: { site: Site; onSave: (change: Omit<SiteChange, 'version'>) => Promise<void> }) {
  const [editing, setEditing] = useState(false)
  const [languages, setLanguages] = useState(site.languages)
  const [first, setFirst] = useState(site.default_language)
  const [error, setError] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)

  function start() {
    setLanguages(site.languages)
    setFirst(site.default_language)
    setError(null)
    setEditing(true)
  }

  async function save() {
    setBusy(true)
    try {
      await onSave({ languages, default_language: first })
      setEditing(false)
    } catch (failure) {
      setError(changeError(failure))
    } finally {
      setBusy(false)
    }
  }

  if (!editing) {
    return (
      <div className="inline-text">
        <div className="inline-text-value">
          <span className="inline-text-label">Languages</span>
          <span>
            {site.languages.map((tag) => languageName(tag)).join(', ')}
            <span className="muted"> · written first in {languageName(site.default_language)}</span>
          </span>
        </div>
        <Button onClick={start}>
          Change<span className="visually-hidden"> languages</span>
        </Button>
      </div>
    )
  }
  return (
    <div className="site-languages-edit">
      <span className="inline-text-label">Languages</span>
      <LanguagesEditor
        languages={languages}
        defaultLanguage={first}
        disabled={busy}
        onChange={(next, nextFirst) => {
          setLanguages(next)
          setFirst(nextFirst)
          setError(null)
        }}
      />
      {error ? (
        <p className="form-error" role="alert">
          {error}
        </p>
      ) : null}
      <div className="inline-edit-row">
        <Button data-variant="solid" disabled={busy} onClick={save}>
          {busy ? 'Saving…' : 'Save languages'}
        </Button>
        <Button disabled={busy} onClick={() => setEditing(false)}>
          Cancel
        </Button>
      </div>
    </div>
  )
}

// How many earlier versions of each entry the site keeps: all, or only the newest.
function KeepSetting({ site, onSave }: { site: Site; onSave: (change: Omit<SiteChange, 'version'>) => Promise<void> }) {
  const [editing, setEditing] = useState(false)
  const [all, setAll] = useState(site.keep_revisions === 0)
  const [count, setCount] = useState<number | undefined>(site.keep_revisions || 50)
  const [error, setError] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)
  const text = site.keep_revisions === 0 ? 'All of them' : `The newest ${site.keep_revisions} of each entry`

  async function save() {
    if (!all && (count === undefined || count < 2 || count > 10000)) {
      setError('Keep between 2 and 10,000 versions, or all of them.')
      return
    }
    setBusy(true)
    try {
      await onSave({ keep_revisions: all ? 0 : count })
      setEditing(false)
    } catch (failure) {
      setError(changeError(failure))
    } finally {
      setBusy(false)
    }
  }

  if (!editing) {
    return (
      <div className="inline-text">
        <div className="inline-text-value">
          <span className="inline-text-label">Earlier versions kept</span>
          <span>{text}</span>
        </div>
        <Button
          onClick={() => {
            setAll(site.keep_revisions === 0)
            setCount(site.keep_revisions || 50)
            setError(null)
            setEditing(true)
          }}
        >
          Change<span className="visually-hidden"> how many versions are kept</span>
        </Button>
      </div>
    )
  }
  return (
    <div className="form">
      <Field>
        <FieldLabel>Earlier versions kept</FieldLabel>
        <RadioGroup value={all ? 'all' : 'newest'} disabled={busy} onValueChange={(next) => setAll(next === 'all')}>
          <Field>
            <Radio value="all">
              <RadioIndicator />
            </Radio>
            <div className="choice-text">
              <FieldLabel>All of them</FieldLabel>
              <FieldDescription>Every change of every entry can be looked at and undone.</FieldDescription>
            </div>
          </Field>
          <Field>
            <Radio value="newest">
              <RadioIndicator />
            </Radio>
            <div className="choice-text">
              <FieldLabel>Only the newest of each entry</FieldLabel>
              <FieldDescription>Older versions go with the next change of an entry.</FieldDescription>
            </div>
          </Field>
        </RadioGroup>
      </Field>
      {all ? null : <NumberField label="How many" value={count} disabled={busy} onChange={setCount} />}
      {error ? (
        <p className="form-error" role="alert">
          {error}
        </p>
      ) : null}
      <div className="inline-edit-row">
        <Button data-variant="solid" disabled={busy} onClick={save}>
          {busy ? 'Saving…' : 'Save'}
        </Button>
        <Button disabled={busy} onClick={() => setEditing(false)}>
          Cancel
        </Button>
      </div>
    </div>
  )
}

function Settings({ site }: { site: Site }) {
  const { user } = useSession()
  const [editing, setEditing] = useState<'name' | 'key' | null>(null)
  const [deleting, setDeleting] = useState(false)
  const update = useMutation({ mutationFn: updateSite })
  const togglePublic = useMutation({ mutationFn: updateSite, meta: { errorToast: (error) => changeError(error) } })
  const remove = useMutation({ mutationFn: deleteSite })
  const mayDelete = user.role === 'admin' && user.all_sites

  // Every change is made on the version on screen, so one made by someone else in between isn't overwritten.
  async function save(change: Omit<SiteChange, 'version'>) {
    try {
      const next = await update.mutateAsync({ id: site.id, version: site.version, ...change })
      // A new short name changes the page's address.
      if (next.key !== site.key) replaceHash(siteHref(next.key, 'settings'))
    } catch (error) {
      throw new Error(changeError(error), { cause: error })
    }
  }

  async function setPublic(next: boolean) {
    await wentThrough(togglePublic.mutateAsync({ id: site.id, version: site.version, public: next }))
  }

  async function destroy(confirm: string) {
    await remove.mutateAsync({ id: site.id, confirm })
    setDeleting(false)
    toast.success(`${site.name} was deleted.`)
    navigateTo(hrefFor('sites'))
  }

  return (
    <>
      <Section title="Site" description="How the site is called here and in the addresses your website uses.">
        <div className="site-settings">
          <InlineText
            label="Name"
            value={site.name}
            empty="No name"
            subject="name of the site"
            editing={editing === 'name'}
            onEditingChange={(open) => setEditing(open ? 'name' : null)}
            validate={nameProblem}
            onSave={async (value) => {
              await save({ name: value })
              setEditing(null)
            }}
          />
          <InlineText
            label="Short name in addresses"
            value={site.key}
            empty="None"
            subject="short name in addresses"
            description="Your website uses it to ask for this site's content; change it there too."
            editing={editing === 'key'}
            onEditingChange={(open) => setEditing(open ? 'key' : null)}
            validate={keyProblem}
            onSave={async (value) => {
              await save({ key: value.toLowerCase() })
              setEditing(null)
            }}
          />
        </div>
      </Section>

      <Section title="Languages" description="The languages this site's content is written in.">
        <LanguagesSetting site={site} onSave={save} />
      </Section>

      <Section title="Reading" description="Who may read what is published on this site.">
        <Field className="switch-field">
          <Switch checked={site.public} disabled={togglePublic.isPending} onCheckedChange={(next) => void setPublic(next === true)}>
            <SwitchThumb />
          </Switch>
          <div className="choice-text">
            <FieldLabel>Anyone may read what is published</FieldLabel>
            <FieldDescription>
              {site.public
                ? 'Your website and anyone else can read the published content. Drafts stay private.'
                : 'Only programs with a key may read the published content, for example your own website.'}
            </FieldDescription>
          </div>
        </Field>
        <ContentAddresses site={site} />
      </Section>

      <WebsiteKeys site={site} />

      <WebhooksSection site={site} />

      <Section title="History" description="Every change of an entry is kept as a version you can compare and go back to.">
        <KeepSetting site={site} onSave={save} />
      </Section>

      {mayDelete ? (
        <Section title="Delete site" tone="danger" description="Deletes the site with all its content. This can't be undone.">
          <div>
            <Button data-variant="destructive" onClick={() => setDeleting(true)}>
              Delete site
            </Button>
          </div>
        </Section>
      ) : null}

      <FormDialog
        open={deleting}
        onOpenChange={setDeleting}
        title={`Delete ${site.name}?`}
        description="The site and all its content are deleted for everyone. People who work only on this site no longer see it."
      >
        <DeleteSiteForm site={site} onDelete={destroy} />
      </FormDialog>
    </>
  )
}

// A site's settings pages are for administrators only.
function AdminSite({ siteKey, children }: { siteKey: string; children: (site: Site) => ReactNode }) {
  const { user } = useSession()
  const { sites, site } = useSite(siteKey)
  if (sites.status === 'pending') return <LoadingState label="Loading the site…" />
  if (sites.status === 'error') {
    return <ErrorState title="Couldn't load the site" message={errorMessage(sites.error)} onRetry={() => sites.refetch()} />
  }
  if (!site) return <SiteNotFound />
  if (user.role !== 'admin') {
    return (
      <EmptyState
        title="Only administrators change a site's settings"
        description="Ask an administrator if something about this site should change."
        action={<a href={siteHref(site.key)}>Go to {site.name}</a>}
      />
    )
  }
  return children(site)
}

export function SiteSettings({ siteKey }: { siteKey: string }) {
  const { site } = useSite(siteKey)
  usePageTitle(site ? `Settings of ${site.name}` : null)
  return (
    <AdminSite siteKey={siteKey}>
      {(site) => (
        <>
          <PageHeader title="Settings" description={site.name} />
          <Settings site={site} />
        </>
      )}
    </AdminSite>
  )
}

// A webhook of a site (id "new" adds one); the page sets its own title.
export function SiteWebhook({ siteKey, id }: { siteKey: string; id: string }) {
  return <AdminSite siteKey={siteKey}>{(site) => <WebhookPage site={site} id={id === 'new' ? null : id} />}</AdminSite>
}
