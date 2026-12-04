import { Button } from '@ui-sdk/react/button'
import { Field as FormField, FieldDescription, FieldError, FieldLabel } from '@ui-sdk/react/field'
import { Input } from '@ui-sdk/react/input'
import { SegmentedControl, SegmentedControlIndicator, SegmentedControlItem } from '@ui-sdk/react/segmented-control'
import { Switch, SwitchThumb } from '@ui-sdk/react/switch'
import { Textarea } from '@ui-sdk/react/textarea'
import { useState } from 'react'
import { useQueries } from '../../../shared/query/index.ts'
import { Check, Choose } from './controls.tsx'
import { addWords, fromLocalInput, toLocalInput } from './entries.ts'
import { entriesKey, listEntries } from './api.ts'
import { labelFromKey, move } from './fields.ts'
import { FormattedText } from './markdown.tsx'
import { MediumInput } from '../media/MediumInput.tsx'
import type { ContentType, Field, Schema, Values } from './types.ts'

// The input for one field's value (in one language), by its kind.

export type InputContext = {
  site: string
  // The site's default language, for the alternative texts of images.
  language: string
  // The site's content types, for links to other entries.
  types: ContentType[]
  // The content type's block types.
  schema: Schema
  disabled: boolean
}

function asString(value: unknown): string {
  return typeof value === 'string' ? value : ''
}

function asList(value: unknown): string[] {
  return Array.isArray(value) ? value.filter((item): item is string => typeof item === 'string') : []
}

function FormattedTextInput({ value, disabled, onChange, label }: { value: string; disabled: boolean; label: string; onChange: (v: string) => void }) {
  const [mode, setMode] = useState<'write' | 'preview'>('write')
  return (
    <div className="formatted-input">
      <SegmentedControl value={mode} onValueChange={(next) => setMode(next === 'preview' ? 'preview' : 'write')} aria-label={`${label}: write or preview`}>
        <SegmentedControlIndicator />
        <SegmentedControlItem value="write">Write</SegmentedControlItem>
        <SegmentedControlItem value="preview">Preview</SegmentedControlItem>
      </SegmentedControl>
      {mode === 'write' ? (
        <Textarea autoResize value={value} disabled={disabled} onValueChange={onChange} />
      ) : (
        <div className="formatted-preview" aria-label={`${label}, preview`}>
          {value.trim() ? <FormattedText text={value} /> : <p className="muted">Nothing written yet.</p>}
        </div>
      )}
      <p className="muted formatted-hint">
        # Heading · **bold** · *italic* · [link](https://…) · - list · &gt; quote
      </p>
    </div>
  )
}

function WordsInput({ value, disabled, label, onChange }: { value: string[]; disabled: boolean; label: string; onChange: (v: string[]) => void }) {
  const [text, setText] = useState('')
  const add = () => {
    if (!text.trim()) return
    onChange(addWords(value, text))
    setText('')
  }
  return (
    <div className="words-input">
      {value.length > 0 ? (
        <ul className="chips" aria-label={label}>
          {value.map((word, index) => (
            <li key={word} className="chip">
              {word}
              <button type="button" className="chip-remove" disabled={disabled} onClick={() => onChange(value.filter((_, i) => i !== index))}>
                <span aria-hidden="true">×</span>
                <span className="visually-hidden">Remove {word}</span>
              </button>
            </li>
          ))}
        </ul>
      ) : null}
      <div className="inline-edit-row">
        <Input
          aria-label={`Add to ${label}`}
          value={text}
          disabled={disabled}
          placeholder="Type and press Enter; commas separate"
          onValueChange={setText}
          onKeyDown={(event) => {
            if (event.key === 'Enter') {
              event.preventDefault()
              add()
            }
          }}
        />
        <Button disabled={disabled || !text.trim()} onClick={add}>
          Add
        </Button>
      </div>
    </div>
  )
}

// Entries a link may point to: of the content types the field allows, or of any.
function useLinkTargets(ctx: InputContext, field: Field) {
  const allowed = field.types && field.types.length > 0 ? ctx.types.filter((t) => field.types!.includes(t.key)) : ctx.types
  const lists = useQueries({
    queries: allowed.map((t) => ({
      queryKey: entriesKey(ctx.site, t.key, '', 0, 200),
      queryFn: () => listEntries(ctx.site, t.key, '', 0, 200),
    })),
  })
  const options = lists.flatMap((list, index) =>
    (list.data?.entries ?? []).map((entry) => ({
      value: entry.id,
      label: allowed.length > 1 ? `${entry.title || 'Untitled'} (${allowed[index].name})` : entry.title || 'Untitled',
    })),
  )
  return { options, pending: lists.some((list) => list.status === 'pending') }
}

function LinkInput({ ctx, field, value, onChange }: { ctx: InputContext; field: Field; value: unknown; onChange: (v: unknown) => void }) {
  const { options, pending } = useLinkTargets(ctx, field)
  const nameOf = (id: string) => options.find((option) => option.value === id)?.label ?? 'An entry that is gone or in the bin'
  const label = field.label || labelFromKey(field.key)
  if (!field.multiple) {
    const current = asString(value)
    return (
      <div className="inline-edit-row link-input">
        <Choose
          label={label}
          value={current}
          options={current && !options.some((o) => o.value === current) ? [...options, { value: current, label: nameOf(current) }] : options}
          placeholder={pending ? 'Loading entries…' : options.length === 0 ? 'No entries to link to yet' : 'Choose an entry'}
          disabled={ctx.disabled}
          onChange={onChange}
        />
        {current ? (
          <Button disabled={ctx.disabled} onClick={() => onChange(undefined)}>
            Clear<span className="visually-hidden"> {label}</span>
          </Button>
        ) : null}
      </div>
    )
  }
  const list = asList(value)
  const rest = options.filter((option) => !list.includes(option.value))
  return (
    <div className="link-list">
      {list.length > 0 ? (
        <ol className="link-items">
          {list.map((id, index) => (
            <li key={id} className="link-item">
              <span>{nameOf(id)}</span>
              <span className="record-actions">
                <Button disabled={ctx.disabled || index === 0} onClick={() => onChange(move(list, index, -1))}>
                  Up<span className="visually-hidden"> {nameOf(id)}</span>
                </Button>
                <Button disabled={ctx.disabled || index === list.length - 1} onClick={() => onChange(move(list, index, 1))}>
                  Down<span className="visually-hidden"> {nameOf(id)}</span>
                </Button>
                <Button disabled={ctx.disabled} onClick={() => onChange(list.filter((_, i) => i !== index))}>
                  Remove<span className="visually-hidden"> {nameOf(id)}</span>
                </Button>
              </span>
            </li>
          ))}
        </ol>
      ) : null}
      <Choose
        label={`Add to ${label}`}
        value=""
        options={rest}
        placeholder={pending ? 'Loading entries…' : rest.length === 0 ? 'No more entries to link to' : 'Choose an entry to add'}
        disabled={ctx.disabled || rest.length === 0}
        onChange={(id) => onChange([...list, id])}
      />
    </div>
  )
}

function BlocksInput({ ctx, field, value, onChange }: { ctx: InputContext; field: Field; value: unknown; onChange: (v: unknown) => void }) {
  const list = Array.isArray(value) ? (value as { type: string; fields?: Values }[]) : []
  const allowed = (ctx.schema.blocks ?? []).filter((block) => field.allowed_blocks?.includes(block.key))
  const set = (index: number, fields: Values) => onChange(list.map((block, i) => (i === index ? { ...block, fields } : block)))
  return (
    <div className="blocks-input">
      {list.length === 0 ? <p className="muted">No blocks yet.</p> : null}
      {list.map((block, index) => {
        const type = (ctx.schema.blocks ?? []).find((candidate) => candidate.key === block.type)
        const name = type?.label || labelFromKey(block.type)
        const fields = block.fields ?? {}
        return (
          <section key={index} className="block-card" aria-label={`Block ${index + 1}: ${name}`}>
            <div className="block-type-head">
              <h4>
                {index + 1}. {name}
              </h4>
              <span className="record-actions">
                <Button disabled={ctx.disabled || index === 0} onClick={() => onChange(move(list, index, -1))}>
                  Up<span className="visually-hidden"> block {index + 1}</span>
                </Button>
                <Button disabled={ctx.disabled || index === list.length - 1} onClick={() => onChange(move(list, index, 1))}>
                  Down<span className="visually-hidden"> block {index + 1}</span>
                </Button>
                <Button disabled={ctx.disabled} onClick={() => onChange(list.filter((_, i) => i !== index))}>
                  Remove<span className="visually-hidden"> block {index + 1}</span>
                </Button>
              </span>
            </div>
            {type ? (
              type.fields.map((inner) => (
                <FieldInput
                  key={inner.key}
                  ctx={ctx}
                  field={inner}
                  value={fields[inner.key]}
                  onChange={(v) => set(index, { ...fields, [inner.key]: v })}
                />
              ))
            ) : (
              <p className="muted">This kind of block no longer exists; remove it.</p>
            )}
          </section>
        )
      })}
      {allowed.length > 0 ? (
        <Choose
          label="Add a block"
          value=""
          options={allowed.map((block) => ({ value: block.key, label: block.label || labelFromKey(block.key) }))}
          placeholder="Choose a kind of block"
          disabled={ctx.disabled}
          onChange={(type) => onChange([...list, { type, fields: {} }])}
        />
      ) : null}
    </div>
  )
}

// One field with its label, help and problems.
export function FieldInput({
  ctx,
  field,
  value,
  problems = [],
  languageNote,
  onChange,
}: {
  ctx: InputContext
  field: Field
  value: unknown
  problems?: string[]
  languageNote?: string
  onChange: (value: unknown) => void
}) {
  const label = field.label || labelFromKey(field.key)
  const invalid = problems.length > 0 ? true : undefined
  const note = [field.required ? 'Required for publishing.' : '', languageNote ?? ''].filter(Boolean).join(' ')
  const help = (
    <>
      {field.help ? <FieldDescription>{field.help}</FieldDescription> : null}
      {note ? <FieldDescription>{note}</FieldDescription> : null}
      {problems.map((problem) => (
        <FieldError key={problem} match>
          {problem}
        </FieldError>
      ))}
    </>
  )

  switch (field.kind) {
    case 'text':
    case 'markdown':
    case 'number':
    case 'date':
      break
    case 'medium':
      return (
        <fieldset className="entry-field" aria-invalid={invalid}>
          <legend>{label}</legend>
          <MediumInput
            site={ctx.site}
            language={ctx.language}
            label={label}
            multiple={field.multiple === true}
            value={value}
            disabled={ctx.disabled}
            onChange={onChange}
          />
          <FormField invalid={invalid}>{help}</FormField>
        </fieldset>
      )
    case 'boolean':
      return (
        <FormField className="switch-field entry-field" invalid={invalid}>
          <Switch checked={value === true} disabled={ctx.disabled} onCheckedChange={(next) => onChange(next === true)}>
            <SwitchThumb />
          </Switch>
          <div className="choice-text">
            <FieldLabel>{label}</FieldLabel>
            {help}
          </div>
        </FormField>
      )
    case 'choice': {
      const options = (field.choices ?? []).map((choice) => ({ value: choice.value, label: choice.label || choice.value }))
      if (field.multiple) {
        const list = asList(value)
        return (
          <fieldset className="ticks entry-field" aria-invalid={invalid}>
            <legend>{label}</legend>
            {options.map((option) => (
              <Check
                key={option.value}
                label={option.label}
                checked={list.includes(option.value)}
                disabled={ctx.disabled}
                onChange={(on) => onChange(on ? [...list, option.value] : list.filter((v) => v !== option.value))}
              />
            ))}
            <FormField invalid={invalid}>{help}</FormField>
          </fieldset>
        )
      }
      return (
        <div className="entry-field">
          <div className="inline-edit-row">
            <Choose label={label} value={asString(value)} options={options} placeholder="Choose one" disabled={ctx.disabled} onChange={onChange} />
            {asString(value) ? (
              <Button disabled={ctx.disabled} onClick={() => onChange(undefined)}>
                Clear<span className="visually-hidden"> {label}</span>
              </Button>
            ) : null}
          </div>
          <FormField invalid={invalid}>{help}</FormField>
        </div>
      )
    }
    case 'reference':
      return (
        <div className="entry-field">
          <LinkInput ctx={ctx} field={field} value={value} onChange={onChange} />
          <FormField invalid={invalid}>{help}</FormField>
        </div>
      )
    case 'list':
      return (
        <FormField className="entry-field" invalid={invalid}>
          <FieldLabel>{label}</FieldLabel>
          <WordsInput value={asList(value)} disabled={ctx.disabled} label={label} onChange={onChange} />
          {help}
        </FormField>
      )
    case 'blocks':
      return (
        <fieldset className="entry-field blocks-field" aria-invalid={invalid}>
          <legend>{label}</legend>
          <BlocksInput ctx={ctx} field={field} value={value} onChange={onChange} />
          <FormField invalid={invalid}>{help}</FormField>
        </fieldset>
      )
  }

  return (
    <FormField className="entry-field" invalid={invalid}>
      <FieldLabel>{label}</FieldLabel>
      {field.kind === 'markdown' ? (
        <FormattedTextInput value={asString(value)} disabled={ctx.disabled} label={label} onChange={onChange} />
      ) : field.kind === 'text' && field.multiline ? (
        <Textarea autoResize value={asString(value)} disabled={ctx.disabled} onValueChange={onChange} />
      ) : field.kind === 'number' ? (
        <Input
          type="number"
          step={field.integer ? 1 : 'any'}
          value={typeof value === 'number' ? String(value) : ''}
          disabled={ctx.disabled}
          onValueChange={(next) => {
            if (next.trim() === '') return onChange(undefined)
            const n = Number(next)
            if (!Number.isNaN(n)) onChange(n)
          }}
        />
      ) : field.kind === 'date' ? (
        <Input
          type={field.with_time ? 'datetime-local' : 'date'}
          value={field.with_time ? toLocalInput(asString(value)) : asString(value)}
          disabled={ctx.disabled}
          onValueChange={(next) => onChange(field.with_time ? fromLocalInput(next) : next)}
        />
      ) : (
        <Input value={asString(value)} disabled={ctx.disabled} onValueChange={onChange} maxLength={field.max_length} />
      )}
      {help}
    </FormField>
  )
}

