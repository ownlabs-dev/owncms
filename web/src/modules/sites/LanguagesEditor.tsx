import { Button } from '@ui-sdk/react/button'
import { Field, FieldDescription, FieldError, FieldLabel } from '@ui-sdk/react/field'
import { Input } from '@ui-sdk/react/input'
import { useState, type KeyboardEvent } from 'react'
import { StatusBadge } from '../../shared/ui/index.ts'
import { addLanguage, languageName, removeLanguage } from './rules.ts'

type LanguagesEditorProps = {
  languages: string[]
  defaultLanguage: string
  onChange: (languages: string[], defaultLanguage: string) => void
  disabled?: boolean
}

// The languages of a site as a list: each by its name, one of them the language content is written in
// first, and a field to add one by its code.
export function LanguagesEditor({ languages, defaultLanguage, onChange, disabled = false }: LanguagesEditorProps) {
  const [draft, setDraft] = useState('')
  const [problem, setProblem] = useState<string | null>(null)

  function add() {
    if (!draft.trim()) return
    const result = addLanguage(languages, draft)
    if ('problem' in result) {
      setProblem(result.problem)
      return
    }
    onChange(result.languages, defaultLanguage || result.languages[0])
    setDraft('')
    setProblem(null)
  }

  function keyDown(event: KeyboardEvent<HTMLInputElement>) {
    // Enter adds the language instead of sending the whole form.
    if (event.key === 'Enter') {
      event.preventDefault()
      add()
    }
  }

  return (
    <div className="languages">
      <ul className="languages-list" aria-label="Languages">
        {languages.map((tag) => {
          const name = languageName(tag)
          const isDefault = tag === defaultLanguage
          return (
            <li key={tag} className="languages-row">
              <span className="languages-name">
                {name}
                {name !== tag ? <span className="muted"> · {tag}</span> : null}
              </span>
              {isDefault ? (
                <StatusBadge tone="positive">Written first</StatusBadge>
              ) : (
                <Button disabled={disabled} onClick={() => onChange(languages, tag)}>
                  Write first<span className="visually-hidden"> in {name}</span>
                </Button>
              )}
              <Button
               
                disabled={disabled || languages.length === 1}
                onClick={() => {
                  const next = removeLanguage(languages, defaultLanguage, tag)
                  onChange(next.languages, next.defaultLanguage)
                }}
              >
                Remove<span className="visually-hidden"> {name}</span>
              </Button>
            </li>
          )
        })}
      </ul>
      <Field name="language" invalid={problem ? true : undefined}>
        <FieldLabel>Add a language</FieldLabel>
        <div className="inline-edit-row">
          <Input
            value={draft}
            placeholder="de, en, fr-CH"
            autoComplete="off"
            autoCapitalize="none"
            spellCheck={false}
            disabled={disabled}
            onKeyDown={keyDown}
            onValueChange={(value) => {
              setDraft(value)
              setProblem(null)
            }}
          />
          <Button disabled={disabled || !draft.trim()} onClick={add}>
            Add
          </Button>
        </div>
        <FieldDescription>Its code, such as de for German or fr-CH for French as written in Switzerland.</FieldDescription>
        {problem ? <FieldError match>{problem}</FieldError> : null}
      </Field>
    </div>
  )
}
