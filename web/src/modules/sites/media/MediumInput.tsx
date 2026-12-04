import { Button } from '@ui-sdk/react/button'
import { DialogClose } from '@ui-sdk/react/dialog'
import { useState } from 'react'
import { errorMessage, isNotFound } from '../../../shared/api/index.ts'
import { keepPreviousData, useQueries, useQuery } from '../../../shared/query/index.ts'
import { ErrorState, FormDialog, LoadingState } from '../../../shared/ui/index.ts'
import { getMedium, listMedia, mediaKey, mediumKey } from './api.ts'
import { MediumThumb } from './MediaPage.tsx'
import { mediumFacts } from './rules.ts'
import type { MediaKind, Medium } from './types.ts'
import { Uploader } from './Uploader.tsx'

const PICK_PAGE = 24

// Choosing images and files for a medium field: the site's media, the newest first, with uploading right there.
function MediaChooser({
  site,
  language,
  taken,
  multiple,
  onChoose,
}: {
  site: string
  language: string
  taken: string[]
  // Several can be chosen one after another; the dialog stays open until Done.
  multiple: boolean
  onChoose: (medium: Medium) => void
}) {
  const [kind, setKind] = useState<MediaKind>('image')
  const [page, setPage] = useState(0)
  const media = useQuery({
    queryKey: mediaKey(site, kind, page * PICK_PAGE, PICK_PAGE),
    queryFn: () => listMedia(site, kind, page * PICK_PAGE, PICK_PAGE),
    placeholderData: keepPreviousData,
  })
  const total = media.data?.total ?? 0
  return (
    <div className="media-chooser">
      <Uploader site={site} compact onUploaded={onChoose} />
      <div className="segmented-row" role="group" aria-label="Which to show">
        {(
          [
            ['image', 'Images'],
            ['file', 'Other files'],
            ['', 'All'],
          ] as const
        ).map(([id, label]) => (
          <Button
            key={id}
            aria-pressed={kind === id}
            data-variant={kind === id ? 'solid' : undefined}
            onClick={() => {
              setKind(id)
              setPage(0)
            }}
          >
            {label}
          </Button>
        ))}
      </div>
      {media.status === 'pending' ? <LoadingState label="Loading the images and files…" /> : null}
      {media.status === 'error' ? (
        <ErrorState title="Couldn't load the images and files" message={errorMessage(media.error)} onRetry={() => media.refetch()} />
      ) : null}
      {media.status === 'success' && total === 0 ? <p className="muted">Nothing here yet. Upload above.</p> : null}
      {media.status === 'success' && total > 0 ? (
        <ul className="media-grid media-grid-pick" aria-label="Images and files to choose from">
          {media.data.media.map((medium) => (
            <li key={medium.id} className="media-card">
              <button type="button" className="media-card-link media-pick" disabled={taken.includes(medium.id)} onClick={() => onChoose(medium)}>
                <MediumThumb site={site} language={language} medium={medium} />
                <span className="media-card-name">{medium.name}</span>
                <span className="visually-hidden">{taken.includes(medium.id) ? ' (chosen already)' : ', choose'}</span>
              </button>
            </li>
          ))}
        </ul>
      ) : null}
      {total > PICK_PAGE ? (
        <nav className="pager" aria-label="Pages">
          {page > 0 ? <Button onClick={() => setPage(page - 1)}>Newer</Button> : <span />}
          <span className="muted">
            {page * PICK_PAGE + 1}–{Math.min(total, (page + 1) * PICK_PAGE)} of {total}
          </span>
          {(page + 1) * PICK_PAGE < total ? <Button onClick={() => setPage(page + 1)}>Older</Button> : <span />}
        </nav>
      ) : null}
      <div className="form-actions">
        <DialogClose>{multiple ? 'Done' : 'Cancel'}</DialogClose>
      </div>
    </div>
  )
}

function asIds(value: unknown, multiple: boolean): string[] {
  if (multiple) return Array.isArray(value) ? value.filter((v): v is string => typeof v === 'string') : []
  return typeof value === 'string' && value ? [value] : []
}

// The value of a medium field: one image or file, or a list of them, each shown with a small picture.
export function MediumInput({
  site,
  language,
  label,
  multiple,
  value,
  disabled,
  onChange,
}: {
  site: string
  language: string
  label: string
  multiple: boolean
  value: unknown
  disabled: boolean
  onChange: (value: unknown) => void
}) {
  const [choosing, setChoosing] = useState(false)
  const ids = asIds(value, multiple)
  const chosen = useQueries({
    queries: ids.map((id) => ({ queryKey: mediumKey(site, id), queryFn: () => getMedium(site, id) })),
  })
  const set = (next: string[]) => onChange(multiple ? next : next[0])
  const move = (index: number, by: number) => {
    const next = [...ids]
    const [item] = next.splice(index, 1)
    next.splice(index + by, 0, item)
    set(next)
  }

  return (
    <div className="medium-input">
      {ids.length > 0 ? (
        <ol className="medium-chosen" aria-label={label}>
          {ids.map((id, index) => {
            const q = chosen[index]
            const name = q?.data?.name ?? (q && isNotFound(q.error) ? 'An image or file that is gone' : 'Loading…')
            return (
              <li key={id} className="medium-chosen-item">
                {q?.data ? <MediumThumb site={site} language={language} medium={q.data} /> : <span className="medium-thumb medium-thumb-file" aria-hidden="true" />}
                <span className="medium-chosen-text">
                  <span>{name}</span>
                  {q?.data ? <span className="muted">{mediumFacts(q.data)}</span> : null}
                </span>
                <span className="record-actions">
                  {multiple ? (
                    <>
                      <Button disabled={disabled || index === 0} onClick={() => move(index, -1)}>
                        Up<span className="visually-hidden"> {name}</span>
                      </Button>
                      <Button disabled={disabled || index === ids.length - 1} onClick={() => move(index, 1)}>
                        Down<span className="visually-hidden"> {name}</span>
                      </Button>
                    </>
                  ) : null}
                  <Button disabled={disabled} onClick={() => set(ids.filter((_, i) => i !== index))}>
                    Remove<span className="visually-hidden"> {name}</span>
                  </Button>
                </span>
              </li>
            )
          })}
        </ol>
      ) : null}
      <div>
        <Button disabled={disabled} onClick={() => setChoosing(true)}>
          {ids.length === 0 ? 'Choose' : multiple ? 'Add more' : 'Choose another'}
          <span className="visually-hidden"> for {label}</span>
        </Button>
      </div>
      <FormDialog
        open={choosing}
        onOpenChange={setChoosing}
        size="wide"
        title={`Choose for ${label}`}
        description="Pick one of the site's images and files, or upload a new one."
      >
        <MediaChooser
          site={site}
          language={language}
          taken={ids}
          multiple={multiple}
          onChoose={(medium) => {
            set(multiple ? [...ids, medium.id] : [medium.id])
            if (!multiple) setChoosing(false)
          }}
        />
      </FormDialog>
    </div>
  )
}
