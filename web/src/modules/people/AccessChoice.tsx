import { Checkbox, CheckboxIndicator } from '@ui-sdk/react/checkbox'
import { Field, FieldDescription, FieldLabel } from '@ui-sdk/react/field'
import { Radio, RadioGroup, RadioIndicator } from '@ui-sdk/react/radio'
import { errorMessage } from '../../shared/api/index.ts'
import { useQuery } from '../../shared/query/index.ts'
import { ErrorState, LoadingState } from '../../shared/ui/index.ts'
import { ROLE_NAME, ROLE_TEXT, toggleSite } from './access.ts'
import { listSiteChoices, siteChoicesKey, type Access } from './api.ts'
import './people.css'

const ALL = 'all'
const SOME = 'some'

// What a person may do: their role, and all sites or the sites ticked.
export function AccessChoice({
  value,
  error,
  disabled,
  onChange,
}: {
  value: Access
  error?: string
  disabled?: boolean
  onChange: (access: Access) => void
}) {
  const sites = useQuery({ queryKey: siteChoicesKey, queryFn: listSiteChoices })
  // A site deleted meanwhile still shows while it is ticked, so it can be unticked.
  const known = sites.data ?? []
  const gone = value.sites.filter((id) => !known.some((site) => site.id === id)).map((id) => ({ id, name: 'A deleted site' }))
  const choices = [...known, ...gone]
  return (
    <>
      <Field>
        <FieldLabel>Role</FieldLabel>
        <RadioGroup
          value={value.role}
          disabled={disabled}
          onValueChange={(next) => (next === 'admin' || next === 'editor' ? onChange({ ...value, role: next }) : null)}
        >
          {(['editor', 'admin'] as const).map((role) => (
            <Field key={role}>
              <Radio value={role}>
                <RadioIndicator />
              </Radio>
              <div className="choice-text">
                <FieldLabel>{ROLE_NAME[role]}</FieldLabel>
                <FieldDescription>{ROLE_TEXT[role]}</FieldDescription>
              </div>
            </Field>
          ))}
        </RadioGroup>
      </Field>
      <Field>
        <FieldLabel>Where they work</FieldLabel>
        <RadioGroup
          value={value.all_sites ? ALL : SOME}
          disabled={disabled}
          onValueChange={(next) => next && onChange({ ...value, all_sites: next === ALL })}
        >
          <Field>
            <Radio value={ALL}>
              <RadioIndicator />
            </Radio>
            <div className="choice-text">
              <FieldLabel>All sites</FieldLabel>
              <FieldDescription>Every site, also the ones added later.</FieldDescription>
            </div>
          </Field>
          <Field>
            <Radio value={SOME}>
              <RadioIndicator />
            </Radio>
            <div className="choice-text">
              <FieldLabel>Only some sites</FieldLabel>
              <FieldDescription>Other sites don't show to them at all.</FieldDescription>
            </div>
          </Field>
        </RadioGroup>
        {value.all_sites ? null : (
          <fieldset className="access-sites" aria-invalid={error ? true : undefined}>
            <legend>Sites</legend>
            {sites.status === 'pending' ? <LoadingState label="Loading sites…" /> : null}
            {sites.status === 'error' ? (
              <ErrorState title="Couldn't load the sites" message={errorMessage(sites.error)} onRetry={() => sites.refetch()} />
            ) : null}
            {sites.status === 'success' && choices.length === 0 ? (
              <p className="muted">There are no sites yet. Add one first.</p>
            ) : null}
            {choices.map((site) => (
              <Field key={site.id} className="access-site">
                <Checkbox
                  checked={value.sites.includes(site.id)}
                  disabled={disabled}
                  onCheckedChange={(next) => onChange({ ...value, sites: toggleSite(value.sites, site.id, next === true) })}
                >
                  <CheckboxIndicator />
                </Checkbox>
                <FieldLabel>{site.name}</FieldLabel>
              </Field>
            ))}
            {error ? (
              <p className="form-error" role="alert">
                {error}
              </p>
            ) : null}
          </fieldset>
        )}
      </Field>
    </>
  )
}
