import { confirm } from '@ui-sdk/react/alert-dialog'
import { Button } from '@ui-sdk/react/button'
import { toast } from '@ui-sdk/react/toast'
import { useState } from 'react'
import { ApiError, errorMessage } from '../../../shared/api/index.ts'
import { formatDateTime, isoTimestamp } from '../../../shared/format/index.ts'
import { usePageTitle } from '../../../shared/hooks/index.ts'
import { useMutation, useQuery } from '../../../shared/query/index.ts'
import { navigateTo } from '../../../shared/routing/index.ts'
import { ArrowLeftIcon, copyText, EmptyState, ErrorState, InlineText, LoadingState, PageHeader, Section } from '../../../shared/ui/index.ts'
import { describeBy } from '../content/entries.ts'
import { languageName, siteHref } from '../rules.ts'
import type { Site } from '../types.ts'
import { deleteMedium, getMedium, mediumFileHref, mediumKey, updateMedium } from './api.ts'
import { MediumThumb } from './MediaPage.tsx'
import { fileNameProblem, isImage, mediumAddress, mediumFacts } from './rules.ts'
import type { Medium } from './types.ts'

const CHANGED_MEANWHILE = 'Someone else changed this in the meantime. It now shows their change; make yours again.'

function changeError(error: unknown): string {
  return error instanceof ApiError && error.status === 409 ? CHANGED_MEANWHILE : errorMessage(error)
}

function Details({ site, medium }: { site: Site; medium: Medium }) {
  const [editing, setEditing] = useState<string | null>(null)
  const [deleteError, setDeleteError] = useState<string | null>(null)
  const update = useMutation({ mutationFn: updateMedium })
  const remove = useMutation({ mutationFn: deleteMedium })
  const address = mediumAddress(window.location.origin, site.key, medium)

  async function save(change: { name?: string; alt?: Record<string, string> }) {
    try {
      await update.mutateAsync({ site: site.key, id: medium.id, version: medium.version, ...change })
      setEditing(null)
    } catch (error) {
      throw new Error(changeError(error), { cause: error })
    }
  }

  async function destroy() {
    setDeleteError(null)
    const yes = await confirm({
      title: `Delete ${medium.name}?`,
      description: "It is gone for good, also for websites that show it. This can't be undone.",
      confirmLabel: 'Delete file',
      cancelLabel: 'Cancel',
    })
    if (!yes) return
    try {
      await remove.mutateAsync({ site: site.key, id: medium.id })
      toast.success(`${medium.name} was deleted.`)
      navigateTo(siteHref(site.key, 'media'))
    } catch (error) {
      setDeleteError(errorMessage(error))
    }
  }

  return (
    <>
      <Section title="Preview">
        <div className="medium-preview">
          {isImage(medium) ? (
            <MediumThumb site={site.key} language={site.default_language} medium={medium} />
          ) : (
            <a href={mediumFileHref(site.key, medium.id)} target="_blank" rel="noreferrer">
              Open {medium.name}
            </a>
          )}
          <p className="muted">
            Uploaded <time dateTime={isoTimestamp(medium.created_at)}>{formatDateTime(medium.created_at)}</time> by {describeBy(medium.created_by)}
          </p>
        </div>
      </Section>

      <Section title="Name" description="The file name visitors see when they download it.">
        <InlineText
          label="File name"
          value={medium.name}
          empty="No name"
          subject="file name"
          editing={editing === 'name'}
          onEditingChange={(open) => setEditing(open ? 'name' : null)}
          validate={fileNameProblem}
          onSave={(value) => save({ name: value })}
        />
      </Section>

      {isImage(medium) ? (
        <Section
          title="Alternative text"
          description="Describes what the image shows, for people who cannot see it and for search engines. Write one per language."
        >
          <div className="site-settings">
            {site.languages.map((lang) => (
              <InlineText
                key={lang}
                label={languageName(lang)}
                value={medium.alt[lang] ?? ''}
                empty={<span className="muted">None yet</span>}
                subject={`alternative text in ${languageName(lang)}`}
                maxLength={500}
                editing={editing === `alt:${lang}`}
                onEditingChange={(open) => setEditing(open ? `alt:${lang}` : null)}
                onSave={(value) => save({ alt: { [lang]: value } })}
              />
            ))}
          </div>
        </Section>
      ) : null}

      <Section title="Address" description="Where websites get the file. It stays the same as long as the file exists.">
        <div className="content-address">
          <code>{address}</code>
          <Button onClick={() => copyText(address)}>
            Copy<span className="visually-hidden"> address of the file</span>
          </Button>
        </div>
      </Section>

      <Section title="Delete" tone="danger" description="Only possible while no entry uses it, also none in the bin.">
        <div>
          <Button data-variant="destructive" disabled={remove.isPending} onClick={destroy}>
            {remove.isPending ? 'Deleting…' : 'Delete file'}
          </Button>
        </div>
        {deleteError ? (
          <p className="form-error" role="alert">
            {deleteError}
          </p>
        ) : null}
      </Section>
    </>
  )
}

// #/sites/<site>/media/<id>: one image or file, its name and alternative texts.
export function MediumPage({ site, id }: { site: Site; id: string }) {
  const medium = useQuery({ queryKey: mediumKey(site.key, id), queryFn: () => getMedium(site.key, id) })
  usePageTitle(medium.data?.name ?? null)
  if (medium.status === 'pending') return <LoadingState label="Loading…" />
  if (medium.status === 'error') {
    if (medium.error instanceof ApiError && medium.error.status === 404) {
      return (
        <EmptyState
          title="Not found"
          description="This image or file doesn't exist (anymore)."
          action={<a href={siteHref(site.key, 'media')}>Go to the images and files</a>}
        />
      )
    }
    return <ErrorState title="Couldn't load it" message={errorMessage(medium.error)} onRetry={() => medium.refetch()} />
  }
  return (
    <>
      <PageHeader
        back={
          <a className="inline-link page-back" href={siteHref(site.key, 'media')}>
            <ArrowLeftIcon /> Images and files
          </a>
        }
        title={medium.data.name}
        description={mediumFacts(medium.data)}
      />
      <Details site={site} medium={medium.data} />
    </>
  )
}
