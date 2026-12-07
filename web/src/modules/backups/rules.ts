import { formatDate, formatDateTime, formatSize, type DateFormatOptions } from '../../shared/format/index.ts'
import type { BackupRun, BackupStatus, NewPlace, Place, PlaceKind, PlaceSecrets, PlaceSettings, Retention, SecretName } from './types.ts'

export const KIND_LABEL: Record<PlaceKind, string> = {
  local: 'Folder on this server',
  s3: 'Object storage (S3-compatible)',
  sftp: 'Server over SFTP',
}

export const SECRET_LABEL: Record<SecretName, string> = {
  secret_access_key: 'secret key',
  password: 'password',
  private_key: 'private key',
  private_key_passphrase: 'passphrase of the private key',
}

// The parts of a backup, as people know them.
export const PART_LABEL: Record<string, string> = {
  database: 'Sites, entries, people and settings',
  key: 'Key to the saved passwords',
  media: 'Images and files',
}

export const DEFAULT_RETENTION: Retention = { last: 0, daily: 7, weekly: 4, monthly: 6 }

// Where a place keeps the backups, in a few words.
export function whereText(settings: PlaceSettings): string {
  switch (settings.kind) {
    case 's3': {
      const bucket = settings.prefix ? `${settings.bucket}/${settings.prefix}` : (settings.bucket ?? '')
      const at = settings.endpoint ? settings.endpoint : `Amazon, region ${settings.region ?? ''}`
      return `Bucket ${bucket} at ${at}`
    }
    case 'sftp':
      return `${settings.user ?? ''}@${settings.addr ?? ''} in ${settings.root ? settings.root : 'the home folder'}`
    default:
      return settings.dir ?? ''
  }
}

// A size for people: "820 KB", "3.4 MB", "1.2 GB", written the same everywhere.
export const sizeText = formatSize

// When backups run, in words: "Every day at 03:00 and 15:30 (server time), next on Dec 8, 2026 at 03:00"
// or "Only when you start one". The times are on the server's clock, so the next backup is too: its date
// and time as the server gives them (with the server's offset), not moved to the browser's time zone.
export function scheduleText(times: string[], nextRun: string | null = null, options?: DateFormatOptions): string {
  if (times.length === 0) return 'Only when you start one'
  const at = times.length === 1 ? times[0] : `${times.slice(0, -1).join(', ')} and ${times[times.length - 1]}`
  const next = nextRun ? /^(\d{4})-(\d{2})-(\d{2})T(\d{2}:\d{2})/.exec(nextRun) : null
  let text = `Every day at ${at} (server time)`
  if (next) {
    const day = new Date(Date.UTC(Number(next[1]), Number(next[2]) - 1, Number(next[3]), 12))
    text += `, next on ${formatDate(day, { ...options, timeZone: 'UTC' })} at ${next[4]}`
  }
  return text
}

// Which backups are kept, in words.
export function retentionText(r: Retention): string {
  const parts: string[] = []
  if (r.last) parts.push(`the newest ${r.last}`)
  if (r.daily) parts.push(`one a day for ${r.daily} ${r.daily === 1 ? 'day' : 'days'}`)
  if (r.weekly) parts.push(`one a week for ${r.weekly} ${r.weekly === 1 ? 'week' : 'weeks'}`)
  if (r.monthly) parts.push(`one a month for ${r.monthly} ${r.monthly === 1 ? 'month' : 'months'}`)
  if (parts.length === 0) return 'Nothing is kept'
  const text = parts.length === 1 ? parts[0] : `${parts.slice(0, -1).join(', ')} and ${parts[parts.length - 1]}`
  return `Keeps ${text}`
}

// What the last run of a place says, for its row: tone and words.
export function lastRunText(place: Place, options?: DateFormatOptions): { tone: 'positive' | 'neutral' | 'warning'; text: string } {
  if (place.running) {
    const p = place.running.progress
    const what = p ? ` (${PART_LABEL[p.part]?.toLowerCase() ?? p.part}, ${p.files} files so far)` : ''
    return { tone: 'neutral', text: `Backing up now${what}` }
  }
  if (place.requested) return { tone: 'neutral', text: 'Starts when the backup under way is done' }
  const run = place.last_run
  if (!run) return { tone: 'neutral', text: 'No backup yet' }
  const when = formatDateTime(run.finished_at, options)
  if (run.status === 'failed') return { tone: 'warning', text: `Failed on ${when}` }
  return { tone: 'positive', text: `Backed up on ${when}, ${sizeText(run.bytes)}` }
}

// One run in a sentence for its row in the list of runs.
export function runSummary(run: BackupRun): string {
  if (run.status === 'failed') return run.error || 'The backup failed.'
  let text = `${run.files} files, ${sizeText(run.bytes)}; ${sizeText(run.new_bytes)} new`
  if (run.pruned > 0) text += `; ${run.pruned} old ${run.pruned === 1 ? 'backup' : 'backups'} removed`
  if (run.skipped > 0) text += `; ${run.skipped === 1 ? '1 file' : `${run.skipped} files`} could not be read and ${run.skipped === 1 ? 'was' : 'were'} left out`
  if (run.error) text += `. ${run.error[0].toUpperCase()}${run.error.slice(1)}`
  return text
}

// Daily times as typed ("3:00, 15:30") to the server's form, or an error for the field.
export function parseTimes(text: string): { times: string[] } | { error: string } {
  const out: string[] = []
  for (const raw of text.split(/[\s,]+/).filter(Boolean)) {
    const m = /^(\d{1,2}):(\d{2})$/.exec(raw)
    if (!m || Number(m[1]) > 23 || Number(m[2]) > 59) return { error: `"${raw}" is not a time like 03:00.` }
    const t = `${m[1].padStart(2, '0')}:${m[2]}`
    if (!out.includes(t)) out.push(t)
  }
  if (out.length > 24) return { error: 'At most 24 times a day.' }
  return { times: out.sort() }
}

// What the form holds, every field as text.
export type PlaceDraft = {
  name: string
  kind: PlaceKind
  dir: string
  endpoint: string
  region: string
  bucket: string
  prefix: string
  pathStyle: boolean
  accessKeyId: string
  secretAccessKey: string
  addr: string
  user: string
  password: string
  privateKey: string
  passphrase: string
  hostKeys: string
  root: string
  times: string
  keepLast: string
  keepDaily: string
  keepWeekly: string
  keepMonthly: string
}

export const emptyDraft: PlaceDraft = {
  name: '',
  kind: 's3',
  dir: '',
  endpoint: '',
  region: '',
  bucket: '',
  prefix: '',
  pathStyle: false,
  accessKeyId: '',
  secretAccessKey: '',
  addr: '',
  user: '',
  password: '',
  privateKey: '',
  passphrase: '',
  hostKeys: '',
  root: '',
  times: '03:00',
  keepLast: '0',
  keepDaily: '7',
  keepWeekly: '4',
  keepMonthly: '6',
}

export function draftOf(place: Place): PlaceDraft {
  const s = place.settings
  return {
    ...emptyDraft,
    name: place.name,
    kind: s.kind,
    dir: s.dir ?? '',
    endpoint: s.endpoint ?? '',
    region: s.region ?? '',
    bucket: s.bucket ?? '',
    prefix: s.prefix ?? '',
    pathStyle: s.path_style ?? false,
    accessKeyId: s.access_key_id ?? '',
    addr: s.addr ?? '',
    user: s.user ?? '',
    hostKeys: (s.host_keys ?? []).join('\n'),
    root: s.root ?? '',
    times: place.schedule.times.join(', '),
    keepLast: String(place.retention.last),
    keepDaily: String(place.retention.daily),
    keepWeekly: String(place.retention.weekly),
    keepMonthly: String(place.retention.monthly),
  }
}

export type DraftErrors = Partial<Record<keyof PlaceDraft, string>>

// Checks the connection fields as the server would, so the person sees it next to the field. saved
// are the secrets already kept (when changing a place): those may stay empty.
export function validateConnection(d: PlaceDraft, saved: SecretName[] = []): DraftErrors {
  const e: DraftErrors = {}
  if (!d.name.trim()) e.name = 'Give the place a name.'
  if (d.kind === 'local') {
    if (!d.dir.trim().startsWith('/')) e.dir = 'Enter the full path of the folder, such as /srv/backups.'
  } else if (d.kind === 's3') {
    if (!d.region.trim()) e.region = 'Enter the region, such as eu-central-1 or fsn1.'
    if (!d.bucket.trim()) e.bucket = 'Enter the bucket.'
    if (!d.accessKeyId.trim()) e.accessKeyId = 'Enter the access key.'
    if (!d.secretAccessKey && !saved.includes('secret_access_key')) e.secretAccessKey = 'Enter the secret key.'
    const endpoint = d.endpoint.trim()
    if (endpoint && !/^https?:\/\/[^\s/]+\/?$/.test(endpoint)) {
      e.endpoint = 'Enter the address of the service, such as https://fsn1.your-objectstorage.com.'
    }
  } else {
    if (!d.addr.trim()) e.addr = 'Enter the server, such as storage.example.com or storage.example.com:23.'
    if (!d.user.trim()) e.user = 'Enter the user name.'
    const hasLogin = d.password || d.privateKey.trim() || saved.includes('password') || saved.includes('private_key')
    if (!hasLogin) e.password = 'Enter a password or a private key.'
    if (!hostKeyLines(d.hostKeys).length) e.hostKeys = "Enter the server's public key."
  }
  return e
}

// Checks the schedule and the numbers of backups to keep.
export function validateSchedule(d: PlaceDraft): DraftErrors {
  const e: DraftErrors = {}
  const times = parseTimes(d.times)
  if ('error' in times) e.times = times.error
  const keys = ['keepLast', 'keepDaily', 'keepWeekly', 'keepMonthly'] as const
  for (const key of keys) {
    if (!/^\d{1,5}$/.test(d[key].trim())) e[key] = 'Enter a number from 0.'
  }
  if (!keys.some((key) => e[key]) && keys.every((key) => Number(d[key]) === 0)) e.keepDaily = 'Keep at least one backup.'
  return e
}

function hostKeyLines(text: string): string[] {
  return text
    .split('\n')
    .map((line) => line.trim())
    .filter((line) => line && !line.startsWith('#'))
}

export function settingsOf(d: PlaceDraft): PlaceSettings {
  switch (d.kind) {
    case 'local':
      return { kind: 'local', dir: d.dir.trim() }
    case 's3':
      return {
        kind: 's3',
        endpoint: d.endpoint.trim(),
        region: d.region.trim(),
        bucket: d.bucket.trim(),
        prefix: d.prefix.trim(),
        path_style: d.pathStyle,
        access_key_id: d.accessKeyId.trim(),
      }
    default:
      return { kind: 'sftp', addr: d.addr.trim(), user: d.user.trim(), host_keys: hostKeyLines(d.hostKeys), root: d.root.trim() }
  }
}

// Only the secrets typed in: empty ones keep what is saved.
export function secretsOf(d: PlaceDraft): PlaceSecrets {
  const s: PlaceSecrets = {}
  if (d.kind === 's3') {
    if (d.secretAccessKey) s.secret_access_key = d.secretAccessKey
  } else if (d.kind === 'sftp') {
    if (d.password) s.password = d.password
    if (d.privateKey.trim()) s.private_key = d.privateKey.trim() + '\n'
    if (d.passphrase) s.private_key_passphrase = d.passphrase
  }
  return s
}

export function retentionOf(d: PlaceDraft): Retention {
  return { last: Number(d.keepLast), daily: Number(d.keepDaily), weekly: Number(d.keepWeekly), monthly: Number(d.keepMonthly) }
}

export function timesOf(d: PlaceDraft): string[] {
  const t = parseTimes(d.times)
  return 'times' in t ? t.times : []
}

export function newPlaceOf(d: PlaceDraft): NewPlace {
  return { name: d.name.trim(), settings: settingsOf(d), secrets: secretsOf(d), schedule: { times: timesOf(d) }, retention: retentionOf(d) }
}

// Polls quickly while a backup runs or waits, so its progress shows.
export function statusPoll(data: BackupStatus | undefined): number {
  return data?.targets.some((t) => t.running || t.requested) ? 2000 : 30000
}
