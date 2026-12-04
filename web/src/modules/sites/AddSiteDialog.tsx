import { Button } from '@ui-sdk/react/button'
import { DialogClose } from '@ui-sdk/react/dialog'
import { Field, FieldDescription, FieldError, FieldLabel } from '@ui-sdk/react/field'
import { Input } from '@ui-sdk/react/input'
import { Switch, SwitchThumb } from '@ui-sdk/react/switch'
import { useState, type FormEvent } from 'react'
import { errorMessage } from '../../shared/api/index.ts'
import { ADD } from '../../shared/areas/index.ts'
import { FormDialog } from '../../shared/ui/index.ts'
import { LanguagesEditor } from './LanguagesEditor.tsx'
import { keyFromName, keyProblem, nameProblem, normalizeLanguage } from './rules.ts'
import type { NewSite } from './types.ts'

type Errors = { name?: string; key?: string; form?: string }

// The browser's language is the first guess for a new site.
function browserLanguage(): string {
  return normalizeLanguage(navigator.language.split('-')[0] ?? '') ?? 'en'
}

function AddSiteForm({ onSubmit }: { onSubmit: (site: NewSite) => Promise<void> }) {
  const [name, setName] = useState('')
  const [key, setKey] = useState('')
  // Until the short name is typed in, it follows the name.
  const [keyTouched, setKeyTouched] = useState(false)
  const [languages, setLanguages] = useState(() => [browserLanguage()])
  const [defaultLanguage, setDefaultLanguage] = useState(() => browserLanguage())
  const [isPublic, setPublic] = useState(true)
  const [errors, setErrors] = useState<Errors>({})
  const [busy, setBusy] = useState(false)
  const shownKey = keyTouched ? key : name.trim() ? keyFromName(name) : ''

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const found: Errors = { name: nameProblem(name) ?? undefined, key: keyProblem(shownKey) ?? undefined }
    if (found.name || found.key) {
      setErrors(found)
      return
    }
    setErrors({})
    setBusy(true)
    try {
      await onSubmit({
        name: name.trim(),
        key: shownKey.trim().toLowerCase(),
        languages,
        default_language: defaultLanguage,
        public: isPublic,
      })
    } catch (error) {
      setErrors({ form: errorMessage(error) })
      setBusy(false)
    }
  }

  return (
    <form className="form" onSubmit={submit} noValidate>
      <Field name="name" invalid={errors.name ? true : undefined}>
        <FieldLabel>Name</FieldLabel>
        <Input
          value={name}
          autoComplete="off"
          placeholder="Company blog"
          autoFocus
          onValueChange={(value) => {
            setName(value)
            setErrors((current) => ({ ...current, name: undefined, form: undefined }))
          }}
        />
        {errors.name ? <FieldError match>{errors.name}</FieldError> : null}
      </Field>

      <Field name="key" invalid={errors.key ? true : undefined}>
        <FieldLabel>Short name in addresses</FieldLabel>
        <Input
          value={shownKey}
          autoComplete="off"
          autoCapitalize="none"
          spellCheck={false}
          placeholder="company-blog"
          onValueChange={(value) => {
            setKeyTouched(true)
            setKey(value)
            setErrors((current) => ({ ...current, key: undefined, form: undefined }))
          }}
        />
        <FieldDescription>Your website uses it to ask for this site's content. Lowercase letters, digits and hyphens.</FieldDescription>
        {errors.key ? <FieldError match>{errors.key}</FieldError> : null}
      </Field>

      <Field>
        <FieldLabel>Languages</FieldLabel>
        <FieldDescription>The languages the site's content is written in. You can add more later.</FieldDescription>
      </Field>
      <LanguagesEditor
        languages={languages}
        defaultLanguage={defaultLanguage}
        disabled={busy}
        onChange={(next, first) => {
          setLanguages(next)
          setDefaultLanguage(first)
        }}
      />

      <Field className="switch-field">
        <Switch checked={isPublic} disabled={busy} onCheckedChange={(next) => setPublic(next === true)}>
          <SwitchThumb />
        </Switch>
        <div className="choice-text">
          <FieldLabel>Anyone may read what is published</FieldLabel>
          <FieldDescription>
            Turn it off when only your own website should read the content, with a key you give it.
          </FieldDescription>
        </div>
      </Field>

      {errors.form ? (
        <p className="form-error" role="alert">
          {errors.form}
        </p>
      ) : null}
      <div className="form-actions">
        <DialogClose disabled={busy}>Cancel</DialogClose>
        <Button type="submit" data-variant="solid" disabled={busy}>
          {busy ? 'Adding…' : ADD.site}
        </Button>
      </div>
    </form>
  )
}

export function AddSiteDialog({
  open,
  onOpenChange,
  onSubmit,
}: {
  open: boolean
  onOpenChange: (open: boolean) => void
  onSubmit: (site: NewSite) => Promise<void>
}) {
  return (
    <FormDialog
      open={open}
      onOpenChange={onOpenChange}
      title={ADD.site}
      description="A website whose content you and your AI assistants write here."
    >
      <AddSiteForm onSubmit={onSubmit} />
    </FormDialog>
  )
}
