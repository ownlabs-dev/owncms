import { Button } from '@ui-sdk/react/button'
import { DialogClose } from '@ui-sdk/react/dialog'
import { Field, FieldDescription, FieldLabel } from '@ui-sdk/react/field'
import { Input } from '@ui-sdk/react/input'
import { SegmentedControl, SegmentedControlIndicator, SegmentedControlItem } from '@ui-sdk/react/segmented-control'
import { toast } from '@ui-sdk/react/toast'
import { useState } from 'react'
import { ApiError, errorMessage } from '../../../shared/api/index.ts'
import { formatDateTime, isoTimestamp } from '../../../shared/format/index.ts'
import { usePageTitle } from '../../../shared/hooks/index.ts'
import { useMutation, useQuery } from '../../../shared/query/index.ts'
import { navigateTo, replaceHash } from '../../../shared/routing/index.ts'
import { ArrowLeftIcon, EmptyState, ErrorState, FormDialog, LoadingState, PageHeader, Section, StatusBadge } from '../../../shared/ui/index.ts'
import { languageName, siteHref } from '../rules.ts'
import type { Site } from '../types.ts'
import { createEntry, deleteEntry, entryAction, entryKey, getEntry, getType, listTypes, typeKey, typesKey, updateEntry, type EntryAction } from './api.ts'
import { describeBy, emptyLanguages, missingForPublishing, parseProblems, STATUS, valueOf, withValue, type Problem } from './entries.ts'
import { withLabels } from './fields.ts'
import { FieldInput } from './FieldInput.tsx'
import type { ContentType, Entry, Values } from './types.ts'

const SLUG_RE = /^[a-z0-9]([a-z0-9-]{0,98}[a-z0-9])?$/
const CHANGED_MEANWHILE = 'Someone else changed this entry in the meantime. Reload it to see their change, then make yours again.'

function problemsOf(error: unknown): { problems: Problem[]; general: string | null } {
  if (error instanceof ApiError && error.status === 400) {
    const problems = parseProblems(error.message)
    if (problems.some((problem) => problem.field)) return { problems, general: null }
  }
  if (error instanceof ApiError && error.status === 409 && /meantime/i.test(error.message)) return { problems: [], general: CHANGED_MEANWHILE }
  return { problems: [], general: errorMessage(error) }
}

function MoveToBin({ name, onConfirm }: { name: string; onConfirm: () => Promise<void> }) {
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)
  return (
    <div className="form">
      <p>{name} goes to the bin, where visitors don't see it. For 30 days it can be restored as it was, published or not.</p>
      {error ? (
        <p className="form-error" role="alert">
          {error}
        </p>
      ) : null}
      <div className="form-actions">
        <DialogClose disabled={busy}>Cancel</DialogClose>
        <Button
          data-variant="destructive"
          disabled={busy}
          onClick={async () => {
            setBusy(true)
            try {
              await onConfirm()
            } catch (failure) {
              setError(errorMessage(failure))
              setBusy(false)
            }
          }}
        >
          {busy ? 'Moving…' : 'Move to the bin'}
        </Button>
      </div>
    </div>
  )
}

function Editor({ site, type, types, entry }: { site: Site; type: ContentType; types: ContentType[]; entry: Entry | null }) {
  const languages = [site.default_language, ...site.languages.filter((l) => l !== site.default_language)]
  const [values, setValues] = useState<Values>(() => entry?.values ?? {})
  const [slug, setSlug] = useState(entry?.slug ?? '')
  const [reason, setReason] = useState('')
  const [language, setLanguage] = useState(languages[0])
  const [problems, setProblems] = useState<Problem[]>([])
  const [general, setGeneral] = useState<string | null>(null)
  const [shown, setShown] = useState(entry?.version ?? 0)
  const [binning, setBinning] = useState(false)
  const create = useMutation({ mutationFn: createEntry })
  const update = useMutation({ mutationFn: updateEntry })
  const act = useMutation({ mutationFn: entryAction })
  const remove = useMutation({ mutationFn: deleteEntry })
  const busy = create.isPending || update.isPending || act.isPending
  const deleted = entry?.status === 'deleted'
  const dirty = entry === null ? Object.keys(values).length > 0 : JSON.stringify(values) !== JSON.stringify(entry.values) || slug !== entry.slug

  // The entry changed on the server (after saving, publishing, or someone else): show it.
  if (entry && entry.version !== shown && !busy) {
    setShown(entry.version)
    setValues(entry.values)
    setSlug(entry.slug)
  }

  const fail = (error: unknown) => {
    const found = problemsOf(error)
    setProblems(found.problems)
    setGeneral(found.general)
    const first = found.problems.find((problem) => problem.language && problem.language !== language)
    if (first?.language && languages.includes(first.language) && !found.problems.some((p) => p.language === language)) setLanguage(first.language)
  }

  const clear = () => {
    setProblems([])
    setGeneral(null)
  }

  function slugProblem(): string | null {
    if (entry === null && !slug.trim()) return null
    return SLUG_RE.test(slug.trim()) ? null : 'The short name may have lowercase letters, digits and hyphens, not at the start or end.'
  }

  // Saves the draft; returns the saved entry, or null when it failed (the problems show).
  async function save(publish = false): Promise<Entry | null> {
    const bad = slugProblem()
    if (bad) {
      setGeneral(bad)
      return null
    }
    clear()
    try {
      if (entry === null) {
        const created = await create.mutateAsync({ site: site.key, type: type.key, values, slug: slug.trim() || undefined, publish, reason: reason.trim() || undefined })
        toast.success(publish ? 'The entry was written and published.' : 'The draft was saved.')
        replaceHash(siteHref(site.key, 'content', type.key, created.id))
        return created
      }
      const saved = await update.mutateAsync({
        site: site.key,
        id: entry.id,
        version: entry.version,
        values,
        replace: true,
        slug: slug.trim() !== entry.slug ? slug.trim() : undefined,
        reason: reason.trim() || undefined,
      })
      setReason('')
      if (!publish) toast.success('The draft was saved.')
      return saved
    } catch (error) {
      fail(error)
      return null
    }
  }

  async function run(action: EntryAction, done: string) {
    if (!entry) return
    clear()
    let version = entry.version
    if (action === 'publish' && dirty) {
      const saved = await save(true)
      if (!saved) return
      version = saved.version
    }
    try {
      await act.mutateAsync({ site: site.key, id: entry.id, action, version, reason: reason.trim() || undefined })
      setReason('')
      toast.success(done)
    } catch (error) {
      fail(error)
    }
  }

  const ctx = { site: site.key, language: site.default_language, types, schema: type.schema, disabled: busy || deleted }
  const missing = missingForPublishing(type.schema, values, site.default_language)
  const empty = emptyLanguages(type.schema, values, languages)
  const translatable = type.schema.fields.some((field) => field.translatable)
  const unplaced = problems.filter((problem) => !problem.field || !type.schema.fields.some((field) => field.key === problem.field))
  const placed = problems.length - unplaced.length
  // The server names fields by their short names; people know their labels.
  const say = (text: string) => withLabels(text, type.schema.fields, languageName)

  return (
    <div className="entry-editor">
      {deleted ? (
        <div className="notice" role="status">
          This entry is in the bin. Restore it to change it again.{' '}
          <Button disabled={busy} onClick={() => void run('restore', 'The entry is back.')}>
            Restore
          </Button>
        </div>
      ) : null}

      {translatable && languages.length > 1 ? (
        <div className="language-switch">
          <span className="inline-text-label" id="language-label">
            Language
          </span>
          <SegmentedControl value={language} onValueChange={(next) => next && setLanguage(String(next))} aria-labelledby="language-label">
            <SegmentedControlIndicator />
            {languages.map((tag) => (
              <SegmentedControlItem key={tag} value={tag}>
                {languageName(tag)}
                {empty.includes(tag) ? (
                  <>
                    <span className="language-empty" aria-hidden="true">
                      {' '}
                      •
                    </span>
                    <span className="visually-hidden"> (required fields empty)</span>
                  </>
                ) : null}
              </SegmentedControlItem>
            ))}
          </SegmentedControl>
          <p className="muted">
            Fields that differ by language show {languageName(language)}. {languageName(site.default_language)} is needed for publishing.
          </p>
        </div>
      ) : null}

      <Section title="Content" description={`The fields of ${type.name}.`}>
        <div className="form">
          {type.schema.fields.map((field) => (
            <FieldInput
              key={field.key}
              ctx={ctx}
              field={field}
              value={valueOf(values, field, language)}
              languageNote={field.translatable && languages.length > 1 ? `In ${languageName(language)}.` : languages.length > 1 ? 'The same in every language.' : undefined}
              problems={problems
                .filter((problem) => problem.field === field.key && (!field.translatable || !problem.language || problem.language === language))
                .map((problem) => say(problem.text))}
              onChange={(next) => {
                setValues(withValue(values, field, language, next))
                clear()
              }}
            />
          ))}
        </div>
      </Section>

      <Section title="Address" description="The short name your website uses for this entry in addresses.">
        <Field>
          <FieldLabel>Short name</FieldLabel>
          <Input value={slug} spellCheck={false} disabled={busy || deleted} placeholder={entry === null ? 'Made from the title' : undefined} onValueChange={(v) => setSlug(v.toLowerCase())} />
          <FieldDescription>
            {entry === null ? 'Leave it empty to make it from the title.' : 'Changing it changes the entry’s address; your website may need to know.'}
          </FieldDescription>
        </Field>
      </Section>

      {deleted ? null : (
        <div className="save-bar">
          {general ? (
            <p className="form-error" role="alert">
              {general}
            </p>
          ) : null}
          {unplaced.length > 0 && !general ? (
            <ul className="form-error" role="alert">
              {unplaced.map((problem) => (
                <li key={problem.text}>{say(problem.text)}</li>
              ))}
            </ul>
          ) : null}
          {placed > 0 ? (
            <p className="form-error" role="alert">
              {placed === 1 ? 'A field above needs' : `${placed} fields above need`} your attention before this can be saved.
            </p>
          ) : null}
          {problems.some((p) => p.field && p.language && p.language !== language) ? (
            <p className="form-error">There are problems in other languages too; switch the language to see them.</p>
          ) : null}
          <Field>
            <FieldLabel>Why? (optional)</FieldLabel>
            <Input value={reason} disabled={busy} placeholder="For example: fixed a typo" onValueChange={setReason} />
            <FieldDescription>Shown in the history next to this change.</FieldDescription>
          </Field>
          {missing.length > 0 ? (
            <p className="muted">
              Before publishing, fill in: {missing.map((field) => field.label || field.key).join(', ')}
              {missing.some((field) => field.translatable) && languages.length > 1 ? ` (in ${languageName(site.default_language)})` : ''}.
            </p>
          ) : null}
          <div className="form-actions entry-actions">
            {entry ? (
              <>
                <Button disabled={busy} onClick={() => setBinning(true)}>
                  Move to the bin
                </Button>
                {entry.status === 'archived' ? (
                  <Button disabled={busy} onClick={() => void run('unarchive', 'The entry is out of the archive.')}>
                    Take out of the archive
                  </Button>
                ) : (
                  <Button disabled={busy} onClick={() => void run('archive', 'The entry was archived.')}>
                    Archive
                  </Button>
                )}
                {entry.status === 'published' || entry.status === 'changed' ? (
                  <Button disabled={busy} onClick={() => void run('unpublish', 'The entry is offline.')}>
                    Take offline
                  </Button>
                ) : null}
              </>
            ) : null}
            <Button disabled={busy || (entry !== null && !dirty)} onClick={() => void save()}>
              {update.isPending || create.isPending ? 'Saving…' : 'Save draft'}
            </Button>
            <Button
              data-variant="solid"
              disabled={busy || (entry !== null && entry.status === 'published' && !dirty)}
              onClick={() => (entry === null ? void save(true) : void run('publish', 'The entry was published.'))}
            >
              {act.isPending ? 'Publishing…' : dirty || entry === null ? 'Save and publish' : 'Publish'}
            </Button>
          </div>
        </div>
      )}

      {entry ? (
        <FormDialog open={binning} onOpenChange={setBinning} title={`Move ${entry.title || 'this entry'} to the bin?`} description="After 30 days it is deleted for good.">
          <MoveToBin
            name={entry.title || 'The entry'}
            onConfirm={async () => {
              await remove.mutateAsync({ site: site.key, id: entry.id, reason: reason.trim() || undefined })
              setBinning(false)
              toast.success('The entry is in the bin.')
              navigateTo(siteHref(site.key, 'content', type.key))
            }}
          />
        </FormDialog>
      ) : null}
    </div>
  )
}

// #/sites/<site>/content/<type>/new writes an entry, #/sites/<site>/content/<type>/<id> changes one.
export function EntryEditor({ site, typeKey: key, entryId }: { site: Site; typeKey: string; entryId: string | null }) {
  const type = useQuery({ queryKey: typeKey(site.key, key), queryFn: () => getType(site.key, key) })
  const types = useQuery({ queryKey: typesKey(site.key), queryFn: () => listTypes(site.key) })
  const entry = useQuery({ queryKey: entryKey(site.key, entryId ?? ''), queryFn: () => getEntry(site.key, entryId ?? ''), enabled: entryId !== null })
  usePageTitle(entryId === null ? `New ${type.data?.name ?? 'entry'}` : (entry.data?.title || (entry.data ? 'Untitled' : null)))
  const back = (
    <a className="inline-link page-back" href={siteHref(site.key, 'content', key)}>
      <ArrowLeftIcon /> {type.data?.name ?? 'Entries'}
    </a>
  )

  if (type.status === 'pending' || types.status === 'pending' || (entryId !== null && entry.status === 'pending')) {
    return <LoadingState label="Loading the entry…" />
  }
  const failed = type.error ?? types.error ?? entry.error
  if (failed) {
    if (failed instanceof ApiError && failed.status === 404) {
      return <EmptyState title="Not found" description="This entry or its content type doesn't exist (anymore)." action={back} />
    }
    return <ErrorState title="Couldn't load the entry" message={errorMessage(failed)} onRetry={() => void Promise.all([type.refetch(), entry.refetch()])} />
  }
  const t = type.data!
  const e = entryId === null ? null : (entry.data ?? null)
  const status = e ? STATUS[e.status] : null
  return (
    <>
      <PageHeader
        back={back}
        title={e ? e.title || 'Untitled' : `New ${t.name}`}
        description={e ? `${t.name} of ${site.name}` : `A new ${t.name} for ${site.name}. It stays a draft until you publish it.`}
        meta={
          e && status ? (
            <ul className="record-facts">
              <li>
                <StatusBadge tone={status.tone}>{status.label}</StatusBadge>
              </li>
              <li>
                Changed <time dateTime={isoTimestamp(e.updated_at)}>{formatDateTime(e.updated_at)}</time> by {describeBy(e.updated_by)}
              </li>
              {e.published_at ? (
                <li>
                  Published <time dateTime={isoTimestamp(e.published_at)}>{formatDateTime(e.published_at)}</time>
                </li>
              ) : null}
            </ul>
          ) : undefined
        }
        actions={e ? <a href={siteHref(site.key, 'content', key, e.id, 'history')}>History</a> : undefined}
      />
      <Editor key={e?.id ?? 'new'} site={site} type={t} types={types.data!} entry={e} />
    </>
  )
}
