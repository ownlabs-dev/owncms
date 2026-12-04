import { Button } from '@ui-sdk/react/button'
import { Field as FormField, FieldDescription, FieldError, FieldLabel } from '@ui-sdk/react/field'
import { Input } from '@ui-sdk/react/input'
import { useState } from 'react'
import { Check, Choose, NumberField } from './controls.tsx'
import { fieldProblem, fieldSummary, keyFromLabel, KINDS, labelFromKey, move, optionsFor } from './fields.ts'
import type { Field, FieldKind } from './types.ts'

// The fields of a content type (or of a block type) as a list: each with its settings in words, moved with
// Up and Down, and edited in place below its row.

export type Context = {
  // The site's content types, for links to other entries (the one being edited included).
  types: { key: string; name: string }[]
  // The block types of the content type, for blocks fields.
  blocks: { key: string; label: string }[]
  // Fields of a block type are never different per language and hold no blocks.
  inBlock: boolean
}

function ChoicesEditor({ field, onChange }: { field: Field; onChange: (field: Field) => void }) {
  const choices = field.choices ?? []
  const set = (index: number, part: 'value' | 'label', text: string) =>
    onChange({ ...field, choices: choices.map((choice, i) => (i === index ? { ...choice, [part]: text } : choice)) })
  return (
    <fieldset className="choices-editor">
      <legend>Values to choose from</legend>
      {choices.length === 0 ? <p className="muted">No values yet.</p> : null}
      {choices.map((choice, index) => (
        <div key={index} className="choices-row">
          <Input aria-label={`Value ${index + 1}`} placeholder="Value" value={choice.value} onValueChange={(v) => set(index, 'value', v)} />
          <Input
            aria-label={`Shown as, value ${index + 1}`}
            placeholder="Shown as (optional)"
            value={choice.label ?? ''}
            onValueChange={(v) => set(index, 'label', v)}
          />
          <Button onClick={() => onChange({ ...field, choices: choices.filter((_, i) => i !== index) })}>
            Remove<span className="visually-hidden"> value {index + 1}</span>
          </Button>
        </div>
      ))}
      <div>
        <Button onClick={() => onChange({ ...field, choices: [...choices, { value: '' }] })}>Add a value</Button>
      </div>
    </fieldset>
  )
}

function Ticks({
  legend,
  empty,
  options,
  selected,
  onChange,
}: {
  legend: string
  empty: string
  options: { key: string; label: string }[]
  selected: string[]
  onChange: (selected: string[]) => void
}) {
  return (
    <fieldset className="ticks">
      <legend>{legend}</legend>
      {options.length === 0 ? <p className="muted">{empty}</p> : null}
      {options.map((option) => (
        <Check
          key={option.key}
          label={option.label}
          checked={selected.includes(option.key)}
          onChange={(on) => onChange(on ? [...selected, option.key] : selected.filter((key) => key !== option.key))}
        />
      ))}
    </fieldset>
  )
}

// The options that fit the field's kind.
function KindOptions({ field, context, onChange }: { field: Field; context: Context; onChange: (field: Field) => void }) {
  const options = optionsFor(field.kind, field.multiple === true)
  const has = (option: string) => options.includes(option as never)
  const words = field.kind === 'list'
  return (
    <div className="kind-options">
      {has('min_length') && !words ? (
        <div className="option-pair">
          <NumberField label="At least (characters)" value={field.min_length} onChange={(v) => onChange({ ...field, min_length: v })} />
          <NumberField label="At most (characters)" value={field.max_length} onChange={(v) => onChange({ ...field, max_length: v })} />
        </div>
      ) : null}
      {has('multiline') ? (
        <Check
          label="Several lines"
          description="Line breaks are kept; otherwise it is one line."
          checked={field.multiline === true}
          onChange={(on) => onChange({ ...field, multiline: on })}
        />
      ) : null}
      {has('min') ? (
        <div className="option-pair">
          <NumberField label="Smallest number" integer={false} value={field.min} onChange={(v) => onChange({ ...field, min: v })} />
          <NumberField label="Largest number" integer={false} value={field.max} onChange={(v) => onChange({ ...field, max: v })} />
        </div>
      ) : null}
      {has('integer') ? (
        <Check label="Whole numbers only" checked={field.integer === true} onChange={(on) => onChange({ ...field, integer: on })} />
      ) : null}
      {has('with_time') ? (
        <Check label="With a time of day" checked={field.with_time === true} onChange={(on) => onChange({ ...field, with_time: on })} />
      ) : null}
      {has('choices') ? <ChoicesEditor field={field} onChange={onChange} /> : null}
      {has('types') ? (
        <Ticks
          legend="Links to entries of"
          empty="There are no content types yet."
          options={context.types.map((type) => ({ key: type.key, label: type.name }))}
          selected={field.types ?? []}
          onChange={(types) => onChange({ ...field, types })}
        />
      ) : null}
      {has('types') && (field.types ?? []).length === 0 ? <p className="muted">None ticked: entries of any content type.</p> : null}
      {has('multiple') ? (
        <Check
          label="Several allowed"
          description={field.kind === 'choice' ? 'More than one value can be chosen.' : 'More than one can be added, in an order.'}
          checked={field.multiple === true}
          onChange={(on) => onChange({ ...field, multiple: on })}
        />
      ) : null}
      {has('allowed_blocks') ? (
        <Ticks
          legend="Block types allowed"
          empty="Add block types below first."
          options={context.blocks.map((block) => ({ key: block.key, label: block.label }))}
          selected={field.allowed_blocks ?? []}
          onChange={(allowed_blocks) => onChange({ ...field, allowed_blocks })}
        />
      ) : null}
      {has('min_items') ? (
        <div className="option-pair">
          <NumberField label={words ? 'At least (words)' : 'At least (items)'} value={field.min_items} onChange={(v) => onChange({ ...field, min_items: v })} />
          <NumberField label={words ? 'At most (words)' : 'At most (items)'} value={field.max_items} onChange={(v) => onChange({ ...field, max_items: v })} />
        </div>
      ) : null}
      {words ? (
        <NumberField label="Longest word (characters)" value={field.max_length} onChange={(v) => onChange({ ...field, max_length: v })} />
      ) : null}
    </div>
  )
}

function FieldForm({
  field,
  isNew,
  siblings,
  context,
  onDone,
  onCancel,
}: {
  field: Field
  isNew: boolean
  siblings: string[]
  context: Context
  onDone: (field: Field) => void
  onCancel: () => void
}) {
  const [draft, setDraft] = useState<Field>(field)
  const [keyTouched, setKeyTouched] = useState(!isNew)
  const [problem, setProblem] = useState<string | null>(null)
  const kinds = context.inBlock ? KINDS.filter((kind) => kind.kind !== 'blocks') : KINDS

  function done() {
    const finished: Field = { ...draft, label: draft.label?.trim() || labelFromKey(draft.key) }
    const found = fieldProblem(finished, siblings, context.blocks.map((block) => block.key), context.inBlock)
    if (found) {
      setProblem(found)
      return
    }
    onDone(finished)
  }

  const change = (next: Field) => {
    setDraft(next)
    setProblem(null)
  }

  return (
    <div className="field-form" role="group" aria-label={isNew ? 'New field' : `Field ${field.label || field.key}`}>
      <div className="option-pair">
        <FormField>
          <FieldLabel>Label</FieldLabel>
          <Input
            value={draft.label ?? ''}
            autoFocus
            onValueChange={(label) => change({ ...draft, label, key: keyTouched ? draft.key : keyFromLabel(label) })}
          />
          <FieldDescription>What people see next to the field.</FieldDescription>
        </FormField>
        <FormField>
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
          <FieldDescription>Websites and AI assistants find the value under it.</FieldDescription>
        </FormField>
      </div>
      <Choose<FieldKind>
        label="Kind"
        value={draft.kind}
        options={kinds.map((kind) => ({ value: kind.kind, label: kind.label }))}
        description={KINDS.find((kind) => kind.kind === draft.kind)?.hint}
        onChange={(kind) => change({ ...draft, kind })}
      />
      <Check
        label="Required"
        description="Needs a value before the entry is published. Drafts may leave it empty."
        checked={draft.required === true}
        onChange={(on) => change({ ...draft, required: on })}
      />
      {context.inBlock ? null : (
        <Check
          label="Different in each language"
          description="One value per language of the site; otherwise one value for all languages."
          checked={draft.translatable === true}
          onChange={(on) => change({ ...draft, translatable: on })}
        />
      )}
      <FormField>
        <FieldLabel>Help</FieldLabel>
        <Input value={draft.help ?? ''} onValueChange={(help) => change({ ...draft, help })} />
        <FieldDescription>A sentence that explains the field, to people and AI assistants. Optional.</FieldDescription>
      </FormField>
      <KindOptions field={draft} context={context} onChange={change} />
      {problem ? (
        <FormField invalid>
          <FieldError match>{problem}</FieldError>
        </FormField>
      ) : null}
      <div className="form-actions">
        <Button onClick={onCancel}>Cancel</Button>
        <Button data-variant="solid" onClick={done}>
          {isNew ? 'Add field' : 'Done'}
        </Button>
      </div>
    </div>
  )
}

export function FieldsEditor({
  fields,
  context,
  level = 3,
  onChange,
}: {
  fields: Field[]
  context: Context
  // The heading level of the fields' names: 3 in a section, 4 inside a block type.
  level?: 3 | 4
  onChange: (fields: Field[]) => void
}) {
  const Title = level === 4 ? 'h4' : 'h3'
  // The row being edited, or "new" for a field being added.
  const [editing, setEditing] = useState<number | 'new' | null>(null)

  return (
    <div className="fields-editor">
      {fields.length === 0 && editing !== 'new' ? <p className="muted">No fields yet.</p> : null}
      {fields.length > 0 ? (
        <ol className="record-list fields-list">
          {fields.map((field, index) => (
            <li key={`${field.key}-${index}`} className="record-row field-row">
              {editing === index ? (
                <FieldForm
                  field={field}
                  isNew={false}
                  siblings={fields.filter((_, i) => i !== index).map((other) => other.key)}
                  context={context}
                  onCancel={() => setEditing(null)}
                  onDone={(next) => {
                    onChange(fields.map((other, i) => (i === index ? next : other)))
                    setEditing(null)
                  }}
                />
              ) : (
                <>
                  <div className="record-main">
                    <Title className="record-title">{field.label || labelFromKey(field.key)}</Title>
                    <p className="record-note muted">
                      {fieldSummary(field)} · <span className="field-key">{field.key}</span>
                    </p>
                  </div>
                  <div className="record-actions field-actions">
                    <Button onClick={() => setEditing(index)} disabled={editing !== null}>
                      Change<span className="visually-hidden"> {field.label || field.key}</span>
                    </Button>
                    <Button disabled={index === 0 || editing !== null} onClick={() => onChange(move(fields, index, -1))}>
                      Up<span className="visually-hidden"> {field.label || field.key}</span>
                    </Button>
                    <Button
                      disabled={index === fields.length - 1 || editing !== null}
                      onClick={() => onChange(move(fields, index, 1))}
                    >
                      Down<span className="visually-hidden"> {field.label || field.key}</span>
                    </Button>
                    <Button disabled={editing !== null} onClick={() => onChange(fields.filter((_, i) => i !== index))}>
                      Remove<span className="visually-hidden"> {field.label || field.key}</span>
                    </Button>
                  </div>
                </>
              )}
            </li>
          ))}
        </ol>
      ) : null}
      {editing === 'new' ? (
        <div className="record-list">
          <div className="record-row">
            <FieldForm
              field={{ key: '', label: '', kind: 'text' }}
              isNew
              siblings={fields.map((field) => field.key)}
              context={context}
              onCancel={() => setEditing(null)}
              onDone={(next) => {
                onChange([...fields, next])
                setEditing(null)
              }}
            />
          </div>
        </div>
      ) : (
        <div>
          <Button onClick={() => setEditing('new')} disabled={editing !== null}>
            Add a field
          </Button>
        </div>
      )}
    </div>
  )
}
