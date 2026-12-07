export type PlaceKind = 'local' | 's3' | 'sftp'

// What is not secret about a place for backups; only the fields of its kind are used.
export type PlaceSettings = {
  kind: PlaceKind
  endpoint?: string
  region?: string
  bucket?: string
  prefix?: string
  path_style?: boolean
  access_key_id?: string
  addr?: string
  user?: string
  host_keys?: string[]
  root?: string
  dir?: string
}

export type SecretName = 'secret_access_key' | 'password' | 'private_key' | 'private_key_passphrase'

// Keys and passwords: sent, never shown again. In a change an empty one keeps what is saved.
export type PlaceSecrets = Partial<Record<SecretName, string>>

export type Schedule = { times: string[] }

export type Retention = { last: number; daily: number; weekly: number; monthly: number }

export type RunPart = { name: 'database' | 'key' | 'media' | string; files: number; bytes: number; new_bytes: number }

export type BackupRun = {
  id: string
  trigger: 'schedule' | 'manual' | string
  status: 'succeeded' | 'failed' | string
  started_at: string
  finished_at: string
  snapshot_id: string
  files: number
  bytes: number
  new_bytes: number
  uploaded: number
  pruned: number
  error: string
  skipped: number
  skipped_first: { path: string; reason: string }[]
  parts: RunPart[]
}

export type Progress = {
  part: string
  files: number
  bytes: number
  new_bytes: number
  uploaded: number
  updated_at: string
}

export type Place = {
  id: string
  name: string
  description: string
  settings: PlaceSettings
  secrets_set: SecretName[]
  repository_id: string
  schedule: Schedule
  retention: Retention
  next_run: string | null
  last_run: BackupRun | null
  last_success: BackupRun | null
  running: { trigger: string; started_at: string; progress: Progress | null } | null
  requested: boolean
  created_by: string
  created_at: string
  updated_at: string
}

export type BackupStatus = {
  scheduled: boolean
  postgres: boolean
  external_media: number
  recovery_key_unconfirmed: boolean
  targets: Place[]
}

export type PlaceAdded = { target: Place; recovery_key?: string }

export type TestResult = { ok: boolean; state?: 'empty' | 'ours' | 'other'; error?: string }

export type Snapshot = {
  id: string
  time: string
  host: string
  parts: string[]
  files: number
  bytes: number
  error?: string
}

export type NewPlace = {
  name: string
  settings: PlaceSettings
  secrets: PlaceSecrets
  schedule: Schedule
  retention: Retention
}

export type PlaceChange = {
  name?: string
  settings?: PlaceSettings
  secrets?: PlaceSecrets
  schedule?: Schedule
  retention?: Retention
}
