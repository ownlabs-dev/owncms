import { Button } from '@ui-sdk/react/button'
import { useId, useRef, useState, type DragEvent } from 'react'
import { errorMessage } from '../../../shared/api/index.ts'
import { useMutation } from '../../../shared/query/index.ts'
import { UploadIcon } from '../../../shared/ui/index.ts'
import { uploadMedium } from './api.ts'
import { ACCEPT, sizeText } from './rules.ts'
import type { Medium } from './types.ts'

type Upload = { key: string; name: string; size: number; state: 'waiting' | 'busy' | 'done' | 'failed'; message?: string }

// Images and files go up one after another; each shows how it went, a failed one says why.
export function Uploader({ site, onUploaded, compact = false }: { site: string; onUploaded?: (medium: Medium) => void; compact?: boolean }) {
  const upload = useMutation({ mutationFn: uploadMedium })
  const [uploads, setUploads] = useState<Upload[]>([])
  const [over, setOver] = useState(false)
  const input = useRef<HTMLInputElement>(null)
  const hintId = useId()
  const busy = uploads.some((u) => u.state === 'busy' || u.state === 'waiting')

  async function send(files: File[]) {
    if (files.length === 0) return
    const batch = files.map((file, index) => ({ key: `${Date.now()}-${index}-${file.name}`, name: file.name, size: file.size, state: 'waiting' as const }))
    setUploads(batch)
    const set = (key: string, change: Partial<Upload>) => setUploads((current) => current.map((u) => (u.key === key ? { ...u, ...change } : u)))
    for (const [index, file] of files.entries()) {
      const { key } = batch[index]
      set(key, { state: 'busy' })
      try {
        const medium = await upload.mutateAsync({ site, file })
        set(key, { state: 'done' })
        onUploaded?.(medium)
      } catch (failure) {
        set(key, { state: 'failed', message: errorMessage(failure) })
      }
    }
  }

  function drop(event: DragEvent<HTMLDivElement>) {
    event.preventDefault()
    setOver(false)
    if (!busy) void send(Array.from(event.dataTransfer.files))
  }

  return (
    <div className="uploader">
      <div
        className={`drop-zone${over ? ' drop-zone-over' : ''}${compact ? ' drop-zone-compact' : ''}`}
        onDragOver={(event) => {
          event.preventDefault()
          setOver(true)
        }}
        onDragLeave={() => setOver(false)}
        onDrop={drop}
      >
        <UploadIcon />
        <p className="drop-zone-text" id={hintId}>
          Drop images or files here, or
        </p>
        <Button disabled={busy} aria-describedby={hintId} onClick={() => input.current?.click()}>
          {busy ? 'Uploading…' : 'Choose files'}
        </Button>
        <input
          ref={input}
          type="file"
          multiple
          accept={ACCEPT}
          className="visually-hidden"
          tabIndex={-1}
          aria-hidden="true"
          onChange={(event) => {
            const files = Array.from(event.target.files ?? [])
            event.target.value = ''
            void send(files)
          }}
        />
        {compact ? null : (
          <p className="muted drop-zone-hint">
            Images, PDF documents, videos, audio, text and office documents. To replace a file, upload the new one and choose
            it in the entries.
          </p>
        )}
      </div>
      {uploads.length > 0 ? (
        <ul className="upload-list" aria-label="Uploads" aria-live="polite">
          {uploads.map((u) => (
            <li key={u.key} className={`upload-item upload-${u.state}`}>
              <span className="upload-name">{u.name}</span>
              <span className="muted">{sizeText(u.size)}</span>
              <span className="upload-state">
                {u.state === 'waiting' ? 'Waiting…' : u.state === 'busy' ? 'Uploading…' : u.state === 'done' ? 'Uploaded' : u.message}
              </span>
            </li>
          ))}
        </ul>
      ) : null}
    </div>
  )
}
