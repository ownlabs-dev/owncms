import { Button } from '@ui-sdk/react/button'
import { DialogClose } from '@ui-sdk/react/dialog'
import { Field, FieldDescription, FieldError, FieldLabel } from '@ui-sdk/react/field'
import { Input } from '@ui-sdk/react/input'
import { Textarea } from '@ui-sdk/react/textarea'
import { toast } from '@ui-sdk/react/toast'
import { useState, type FormEvent } from 'react'
import { ApiError, errorMessage } from '../../../shared/api/index.ts'
import { usePageTitle } from '../../../shared/hooks/index.ts'
import { useMutation, useQuery } from '../../../shared/query/index.ts'
import { navigateTo, replaceHash } from '../../../shared/routing/index.ts'
import { ArrowLeftIcon, EmptyState, ErrorState, FormDialog, LoadingState, PageHeader, Section } from '../../../shared/ui/index.ts'
import type { Site } from '../types.ts'
import { createType, deleteType, getType, listTypes, typeKey, typesKey, updateType } from './api.ts'
import { FieldsEditor } from './FieldsEditor.tsx'
import { cleanSchema, keyFromLabel, keyProblem, labelFromKey, move, schemaProblem, withLabels } from './fields.ts'
import { languageName, siteHref } from '../rules.ts'
import type { BlockType, ContentType, Schema } from './types.ts'

const AFFECTS_ENTRIES = 'affects_entries'

type Draft = { name: string; key: string; description: string; schema: Schema }

function draftOf(type: ContentType | null): Draft {
  if (!type) return { name: '', key: '', description: '', schema: { fields: [], blocks: [] } }
  return { name: type.name, key: type.key, description: type.description, schema: { fields: type.schema.fields, blocks: type.schema.blocks ?? [] } }
}

function BlockTypesEditor({
  blocks,
  types,
  onChange,
}: {
  blocks: BlockType[]
  types: { key: string; name: string }[]
  onChange: (blocks: BlockType[]) => void
}) {
  const set = (index: number, block: BlockType) => onChange(blocks.map((other, i) => (i === index ? block : other)))
  return (
    <div className="block-types">
      {blocks.length === 0 ? <p className="muted">No block types. Add one for a blocks field, such as a hero or a call to action.</p> : null}
      {blocks.map((block, index) => (
        <div key={index} className="block-type-card">
          <div className="block-type-head">
            <h3>{block.label || labelFromKey(block.key) || 'New block type'}</h3>
            <div className="record-actions">
              <Button disabled={index === 0} onClick={() => onChange(move(blocks, index, -1))}>
                Up<span className="visually-hidden"> {block.label}</span>
              </Button>
              <Button disabled={index === blocks.length - 1} onClick={() => onChange(move(blocks, index, 1))}>
                Down<span className="visually-hidden"> {block.label}</span>
              </Button>
              <Button onClick={() => onChange(blocks.filter((_, i) => i !== index))}>
                Remove<span className="visually-hidden"> {block.label}</span>
              </Button>
            </div>
          </div>
          <div className="option-pair">
            <Field>
              <FieldLabel>Label</FieldLabel>
              <Input
                value={block.label ?? ''}
                onValueChange={(label) => {
                  // The short name follows the label until the block type is saved with blocks using it.
                  const follows = !block.key || block.key === keyFromLabel(block.label ?? '', 'block')
                  set(index, { ...block, label, key: follows ? keyFromLabel(label, 'block') : block.key })
                }}
              />
            </Field>
            <Field>
              <FieldLabel>Short name</FieldLabel>
              <Input value={block.key} spellCheck={false} onValueChange={(key) => set(index, { ...block, key: key.toLowerCase() })} />
            </Field>
          </div>
          <Field>
            <FieldLabel>Help</FieldLabel>
            <Input value={block.help ?? ''} onValueChange={(help) => set(index, { ...block, help })} />
          </Field>
          <FieldsEditor
            fields={block.fields}
            level={4}
            context={{ types, blocks: [], inBlock: true }}
            onChange={(fields) => set(index, { ...block, fields })}
          />
        </div>
      ))}
      <div>
        <Button onClick={() => onChange([...blocks, { key: '', label: '', fields: [] }])}>Add a block type</Button>
      </div>
    </div>
  )
}

function DeleteTypeForm({ type, onDelete }: { type: ContentType; onDelete: (confirm: string) => Promise<void> }) {
  const [confirm, setConfirm] = useState('')
  const [error, setError] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (confirm.trim() !== type.name && confirm.trim() !== type.key) {
      setError(`Type ${type.name} to confirm.`)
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
      <Field invalid={error ? true : undefined}>
        <FieldLabel>Type {type.name} to confirm</FieldLabel>
        <Input value={confirm} autoComplete="off" autoFocus onValueChange={(v) => (setConfirm(v), setError(null))} />
        {error ? <FieldError match>{error}</FieldError> : null}
      </Field>
      <div className="form-actions">
        <DialogClose disabled={busy}>Cancel</DialogClose>
        <Button type="submit" data-variant="destructive" disabled={busy}>
          {busy ? 'Deleting…' : 'Delete content type'}
        </Button>
      </div>
    </form>
  )
}

function Editor({ site, type, types }: { site: Site; type: ContentType | null; types: ContentType[] }) {
  const [draft, setDraft] = useState<Draft>(() => draftOf(type))
  const [shownVersion, setShownVersion] = useState(type?.version ?? 0)
  const [keyTouched, setKeyTouched] = useState(false)
  const [problem, setProblem] = useState<string | null>(null)
  // The server asks before a change removes values of entries: its question, shown with "Change anyway".
  const [question, setQuestion] = useState<string | null>(null)
  const [deleting, setDeleting] = useState(false)
  const create = useMutation({ mutationFn: createType })
  const update = useMutation({ mutationFn: updateType })
  const remove = useMutation({ mutationFn: deleteType })
  const busy = create.isPending || update.isPending
  const isNew = type === null

  // The type changed on the server (after saving, or someone else): show it, unless there are changes here.
  if (type && type.version !== shownVersion && !busy) {
    setShownVersion(type.version)
    setDraft(draftOf(type))
  }

  const change = (next: Draft) => {
    setDraft(next)
    setProblem(null)
    setQuestion(null)
  }

  // Other content types links may point to, and this one.
  const linkTypes = [
    ...types.filter((other) => other.key !== draft.key).map((other) => ({ key: other.key, name: other.name })),
    ...(draft.key ? [{ key: draft.key, name: draft.name || 'This content type' }] : []),
  ]

  async function save(confirm = false) {
    const name = draft.name.trim()
    if (!name) return setProblem('Enter a name for the content type.')
    if (isNew) {
      const key = keyProblem(draft.key, types.map((other) => other.key), 'content type')
      if (key) return setProblem(key)
    }
    const found = schemaProblem(draft.schema)
    if (found) return setProblem(found)
    const schema = cleanSchema(draft.schema)
    try {
      if (isNew) {
        const created = await create.mutateAsync({ site: site.key, key: draft.key, name, description: draft.description.trim(), schema })
        toast.success(`${created.name} was added.`)
        replaceHash(siteHref(site.key, 'types', created.key))
        return
      }
      await update.mutateAsync({
        site: site.key,
        type: type.key,
        version: type.version,
        name,
        description: draft.description.trim(),
        schema,
        confirm,
      })
      setQuestion(null)
      toast.success('The content type was saved.')
    } catch (error) {
      if (error instanceof ApiError && error.code === AFFECTS_ENTRIES) {
        setQuestion(error.message)
        return
      }
      if (error instanceof ApiError && error.status === 409 && /meantime/i.test(error.message)) {
        setProblem('Someone else changed this content type in the meantime. Reload it to see their change, then make yours again.')
        return
      }
      setProblem(errorMessage(error))
    }
  }

  async function destroy(confirm: string) {
    if (!type) return
    await remove.mutateAsync({ site: site.key, type: type.key, confirm })
    setDeleting(false)
    toast.success(`${type.name} was deleted.`)
    navigateTo(siteHref(site.key, 'types'))
  }

  return (
    <form
      className="type-editor"
      noValidate
      onSubmit={(event) => {
        event.preventDefault()
        void save()
      }}
    >
      <Section title="Content type" description="What this kind of content is called, and what it is for.">
        <div className="form">
          <Field>
            <FieldLabel>Name</FieldLabel>
            <Input
              value={draft.name}
              autoFocus={isNew}
              onValueChange={(name) =>
                change({ ...draft, name, key: isNew && !keyTouched ? keyFromLabel(name, 'content') : draft.key })
              }
            />
            <FieldDescription>For example Blog post, Page, Product or Team member.</FieldDescription>
          </Field>
          {isNew ? (
            <Field>
              <FieldLabel>Short name</FieldLabel>
              <Input
                value={draft.key}
                spellCheck={false}
                autoComplete="off"
                onValueChange={(key) => {
                  setKeyTouched(true)
                  change({ ...draft, key: key.toLowerCase() })
                }}
              />
              <FieldDescription>
                Websites and AI assistants ask for this content under it. It can't be changed later, so they keep working when you
                rename the content type.
              </FieldDescription>
            </Field>
          ) : (
            <p className="muted">
              Short name <span className="field-key">{type.key}</span>, which doesn't change.
            </p>
          )}
          <Field>
            <FieldLabel>Description</FieldLabel>
            <Textarea autoResize value={draft.description} onValueChange={(description) => change({ ...draft, description })} />
            <FieldDescription>What entries of this kind are for. AI assistants read it too. Optional.</FieldDescription>
          </Field>
        </div>
      </Section>

      <Section title="Fields" description="What every entry of this kind has. Fields at the top come first in the form.">
        <FieldsEditor
          fields={draft.schema.fields}
          context={{ types: linkTypes, blocks: (draft.schema.blocks ?? []).map((b) => ({ key: b.key, label: b.label || b.key })), inBlock: false }}
          onChange={(fields) => change({ ...draft, schema: { ...draft.schema, fields } })}
        />
      </Section>

      <Section title="Block types" description="Parts a blocks field can hold, each with fields of its own.">
        <BlockTypesEditor
          blocks={draft.schema.blocks ?? []}
          types={linkTypes}
          onChange={(blocks) => change({ ...draft, schema: { ...draft.schema, blocks } })}
        />
      </Section>

      <div className="save-bar">
        {problem ? (
          <p className="form-error" role="alert">
            {problem}
          </p>
        ) : null}
        {question ? (
          <div className="notice affects-entries" role="alert">
            <p>{withLabels(question.replace(/; repeat it with confirm to change them\.?$/i, '.'), [...(type?.schema.fields ?? []), ...draft.schema.fields], languageName)}</p>
            <p>Those values are removed from the entries. Earlier versions keep them.</p>
            <div className="form-actions">
              <Button onClick={() => setQuestion(null)}>Not now</Button>
              <Button data-variant="destructive" disabled={busy} onClick={() => void save(true)}>
                Change anyway
              </Button>
            </div>
          </div>
        ) : null}
        <div className="form-actions">
          <a href={siteHref(site.key, 'types')}>Cancel</a>
          <Button type="submit" data-variant="solid" disabled={busy}>
            {busy ? 'Saving…' : isNew ? 'Add content type' : 'Save content type'}
          </Button>
        </div>
      </div>

      {type ? (
        <>
          <Section title="Delete content type" tone="danger" description="Deletes the content type with all its entries. This can't be undone.">
            <div>
              <Button data-variant="destructive" onClick={() => setDeleting(true)}>
                Delete content type
              </Button>
            </div>
          </Section>
          <FormDialog
            open={deleting}
            onOpenChange={setDeleting}
            title={`Delete ${type.name}?`}
            description="The content type and all its entries are deleted for everyone, with their earlier versions."
          >
            <DeleteTypeForm type={type} onDelete={destroy} />
          </FormDialog>
        </>
      ) : null}
    </form>
  )
}

// #/sites/<site>/types/new adds a content type, #/sites/<site>/types/<key> changes one.
export function TypeEditor({ site, typeKey: key }: { site: Site; typeKey: string | null }) {
  const types = useQuery({ queryKey: typesKey(site.key), queryFn: () => listTypes(site.key) })
  const one = useQuery({
    queryKey: typeKey(site.key, key ?? ''),
    queryFn: () => getType(site.key, key ?? ''),
    enabled: key !== null,
  })
  const title = key === null ? 'Add content type' : (one.data?.name ?? null)
  usePageTitle(title)
  const back = (
    <a className="inline-link page-back" href={siteHref(site.key, 'types')}>
      <ArrowLeftIcon /> Fields and types
    </a>
  )

  if (types.status === 'pending' || (key !== null && one.status === 'pending')) return <LoadingState label="Loading the content type…" />
  if (types.status === 'error') {
    return <ErrorState title="Couldn't load the content types" message={errorMessage(types.error)} onRetry={() => types.refetch()} />
  }
  if (key !== null && one.status === 'error') {
    if (one.error instanceof ApiError && one.error.status === 404) {
      return <EmptyState title="Content type not found" description="It doesn't exist (anymore)." action={back} />
    }
    return <ErrorState title="Couldn't load the content type" message={errorMessage(one.error)} onRetry={() => one.refetch()} />
  }
  const type = key === null ? null : (one.data ?? null)
  return (
    <>
      <PageHeader
        back={back}
        title={type ? type.name : 'Add content type'}
        description={type ? `${site.name} · ${type.schema.fields.length === 1 ? '1 field' : `${type.schema.fields.length} fields`}` : `A new kind of content for ${site.name}.`}
      />
      <Editor key={type?.id ?? 'new'} site={site} type={type} types={types.data} />
    </>
  )
}
