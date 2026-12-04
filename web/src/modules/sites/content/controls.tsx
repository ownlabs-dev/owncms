import { Checkbox, CheckboxIndicator } from '@ui-sdk/react/checkbox'
import { Field, FieldDescription, FieldLabel } from '@ui-sdk/react/field'
import { Input } from '@ui-sdk/react/input'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@ui-sdk/react/select'
import type { ReactNode } from 'react'

// Small form controls the editors of content types and entries share.

export function Check({
  label,
  description,
  checked,
  disabled,
  onChange,
}: {
  label: string
  description?: ReactNode
  checked: boolean
  disabled?: boolean
  onChange: (checked: boolean) => void
}) {
  return (
    <Field className="check-field">
      <Checkbox checked={checked} disabled={disabled} onCheckedChange={(next) => onChange(next === true)}>
        <CheckboxIndicator />
      </Checkbox>
      <div className="choice-text">
        <FieldLabel>{label}</FieldLabel>
        {description ? <FieldDescription>{description}</FieldDescription> : null}
      </div>
    </Field>
  )
}

// A number that may be left empty (undefined).
export function NumberField({
  label,
  description,
  value,
  integer = true,
  disabled,
  onChange,
}: {
  label: string
  description?: string
  value: number | undefined
  integer?: boolean
  disabled?: boolean
  onChange: (value: number | undefined) => void
}) {
  return (
    <Field className="number-field">
      <FieldLabel>{label}</FieldLabel>
      <Input
        type="number"
        inputMode={integer ? 'numeric' : 'decimal'}
        step={integer ? 1 : 'any'}
        value={value === undefined ? '' : String(value)}
        disabled={disabled}
        onValueChange={(next) => {
          if (next.trim() === '') return onChange(undefined)
          const parsed = Number(next)
          if (!Number.isNaN(parsed)) onChange(integer ? Math.trunc(parsed) : parsed)
        }}
      />
      {description ? <FieldDescription>{description}</FieldDescription> : null}
    </Field>
  )
}

export function Choose<T extends string>({
  label,
  description,
  value,
  options,
  disabled,
  placeholder,
  onChange,
}: {
  label: string
  description?: ReactNode
  value: T | ''
  options: { value: T; label: string }[]
  disabled?: boolean
  placeholder?: string
  onChange: (value: T) => void
}) {
  return (
    <Field>
      <FieldLabel>{label}</FieldLabel>
      <Select
        items={options}
        value={value || null}
        placeholder={placeholder}
        disabled={disabled}
        onValueChange={(next) => next && onChange(next as T)}
      >
        <SelectTrigger>
          <SelectValue />
        </SelectTrigger>
        <SelectContent>
          {options.map((option) => (
            <SelectItem key={option.value} value={option.value}>
              {option.label}
            </SelectItem>
          ))}
        </SelectContent>
      </Select>
      {description ? <FieldDescription>{description}</FieldDescription> : null}
    </Field>
  )
}
